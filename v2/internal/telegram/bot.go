package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ti-tickets-v2/internal/security"
)

type Bot struct {
	token      string
	groupID    int64
	adminIDs   map[int64]struct{}
	pool       *pgxpool.Pool
	uploadDir  string
	httpClient *http.Client

	mu       sync.RWMutex
	username string
	enabled  bool
}

type TicketAlert struct {
	IDTicket     int
	Nombre       string
	Oficina      string
	Centro       string
	Cargo        string
	Categoria    string
	Falla        string
	AdjuntoPath  string
	AdjuntoMime  string
}

func NewBot(token string, groupID int64, adminIDs map[int64]struct{}, pool *pgxpool.Pool, uploadDir string) *Bot {
	enabled := strings.TrimSpace(token) != "" && groupID != 0
	return &Bot{
		token:     strings.TrimSpace(token),
		groupID:   groupID,
		adminIDs:  adminIDs,
		pool:      pool,
		uploadDir: uploadDir,
		httpClient: &http.Client{
			Timeout: 40 * time.Second,
		},
		enabled: enabled,
	}
}

func (b *Bot) Enabled() bool {
	return b.enabled
}

func (b *Bot) Username() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.username
}

func (b *Bot) DeepLink(rawToken string) string {
	u := b.Username()
	if !b.enabled || u == "" || rawToken == "" {
		return ""
	}
	return fmt.Sprintf("https://t.me/%s?start=t_%s", u, rawToken)
}

func (b *Bot) TopicLink(topicID int) string {
	if !b.enabled || topicID <= 0 {
		return ""
	}
	// Los IDs de supergrupo en Telegram son -100xxxxxxxxxx; los enlaces internos omiten "-100"
	gidStr := strconv.FormatInt(b.groupID, 10)
	if strings.HasPrefix(gidStr, "-100") {
		return fmt.Sprintf("https://t.me/c/%s/%d", strings.TrimPrefix(gidStr, "-100"), topicID)
	}
	return ""
}

func (b *Bot) Start(ctx context.Context) {
	if !b.enabled {
		slog.Info("Bot de Telegram desactivado (configura TELEGRAM_BOT_TOKEN y TELEGRAM_GROUP_ID para activarlo)")
		return
	}

	var me struct {
		Username string `json:"username"`
	}
	if err := b.callJSON(ctx, "getMe", nil, &me); err != nil {
		slog.Error("No se pudo validar el bot de Telegram con getMe", "error", err)
		// Continúa reintentando en background para no tumbar la app web
	} else {
		b.mu.Lock()
		b.username = me.Username
		b.mu.Unlock()
		slog.Info("Bot de Telegram conectado", "username", me.Username)
	}

	var offset int64
	backoff := 2 * time.Second

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		if b.Username() == "" {
			var info struct {
				Username string `json:"username"`
			}
			if err := b.callJSON(ctx, "getMe", nil, &info); err == nil && info.Username != "" {
				b.mu.Lock()
				b.username = info.Username
				b.mu.Unlock()
				slog.Info("Bot de Telegram conectado", "username", info.Username)
			}
		}

		updates, err := b.getUpdates(ctx, offset)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Warn("Error en getUpdates de Telegram", "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			if backoff < 30*time.Second {
				backoff *= 2
			}
			continue
		}
		backoff = 2 * time.Second

		for _, upd := range updates {
			if upd.UpdateID >= offset {
				offset = upd.UpdateID + 1
			}
			b.handleUpdate(ctx, upd)
		}
	}
}

func (b *Bot) NotifyNewTicket(ctx context.Context, alert TicketAlert) {
	if !b.enabled {
		return
	}
	cCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	topicTitle := fmt.Sprintf("#%d | %s — %s", alert.IDTicket, alert.Nombre, alert.Centro)
	if len([]rune(topicTitle)) > 120 {
		topicTitle = string([]rune(topicTitle)[:120])
	}

	var topicID int
	var topicResp struct {
		MessageThreadID int `json:"message_thread_id"`
	}
	err := b.callJSON(cCtx, "createForumTopic", map[string]any{
		"chat_id": b.groupID,
		"name":    topicTitle,
	}, &topicResp)
	if err != nil {
		slog.Warn("No se pudo crear Topic (verifica que el supergrupo tenga Temas activados); enviando al chat principal", "ticket", alert.IDTicket, "error", err)
	} else {
		topicID = topicResp.MessageThreadID
		_, _ = b.pool.Exec(cCtx, `UPDATE tickets SET telegram_topic_id = $1 WHERE id_ticket = $2`, topicID, alert.IDTicket)
	}

	msgText := fmt.Sprintf(
		"🆕 <b>Nuevo Ticket #%d en espera</b>\n"+
			"👤 <b>Usuario:</b> %s\n"+
			"🏢 <b>Centro:</b> %s | <b>Oficina:</b> %s\n"+
			"💼 <b>Cargo:</b> %s\n"+
			"🛠 <b>Categoría:</b> %s\n"+
			"📝 <b>Falla:</b> %s\n\n"+
			"<i>Responde en este tema para hablar con el usuario en tiempo real o usa /resolver &lt;solución&gt;.</i>",
		alert.IDTicket,
		html.EscapeString(alert.Nombre),
		html.EscapeString(alert.Centro),
		html.EscapeString(nonEmpty(alert.Oficina, "-")),
		html.EscapeString(nonEmpty(alert.Cargo, "-")),
		html.EscapeString(alert.Categoria),
		html.EscapeString(alert.Falla),
	)

	payload := map[string]any{
		"chat_id":    b.groupID,
		"text":       msgText,
		"parse_mode": "HTML",
		"reply_markup": map[string]any{
			"inline_keyboard": [][]map[string]string{
				{
					{"text": "🟡 Tomar / En proceso", "callback_data": fmt.Sprintf("take:%d", alert.IDTicket)},
					{"text": "🟢 Resolver", "callback_data": fmt.Sprintf("resolve_prompt:%d", alert.IDTicket)},
				},
			},
		},
	}
	if topicID > 0 {
		payload["message_thread_id"] = topicID
	}
	if err := b.callJSON(cCtx, "sendMessage", payload, nil); err != nil {
		slog.Error("Error enviando alerta de ticket a Telegram", "ticket", alert.IDTicket, "error", err)
	}

	if alert.AdjuntoPath != "" {
		caption := fmt.Sprintf("Captura adjunta — Ticket #%d", alert.IDTicket)
		if err := b.sendPhoto(cCtx, b.groupID, topicID, alert.AdjuntoPath, caption); err != nil {
			slog.Warn("Error enviando captura a Telegram", "ticket", alert.IDTicket, "error", err)
		}
	}
}

func (b *Bot) NotifyResolved(ctx context.Context, ticketID int, tecnico, solucion string) {
	if !b.enabled {
		return
	}
	cCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	var chatID *int64
	var topicID *int
	err := b.pool.QueryRow(cCtx, `SELECT telegram_chat_id, telegram_topic_id FROM tickets WHERE id_ticket = $1`, ticketID).Scan(&chatID, &topicID)
	if err != nil {
		return
	}
	if topicID != nil && *topicID > 0 {
		_ = b.callJSON(cCtx, "sendMessage", map[string]any{
			"chat_id":           b.groupID,
			"message_thread_id": *topicID,
			"text":              fmt.Sprintf("✅ Ticket #%d resuelto por %s.\nSolución: %s", ticketID, tecnico, nonEmpty(solucion, "-")),
		}, nil)
	}
	if chatID != nil && *chatID != 0 {
		_ = b.callJSON(cCtx, "sendMessage", map[string]any{
			"chat_id": *chatID,
			"text":    fmt.Sprintf("✅ Tu Ticket #%d ha sido resuelto por %s.\nSolución: %s\nGracias por comunicarte con OTIC.", ticketID, tecnico, nonEmpty(solucion, "Atendido por soporte técnico.")),
		}, nil)
	}
}

// --- Estructuras mínimas de Telegram Bot API ---

type tgUpdate struct {
	UpdateID      int64            `json:"update_id"`
	Message       *tgMessage       `json:"message"`
	CallbackQuery *tgCallbackQuery `json:"callback_query"`
}

type tgMessage struct {
	MessageID       int64       `json:"message_id"`
	MessageThreadID int         `json:"message_thread_id"`
	From            *tgUser     `json:"from"`
	Chat            tgChat      `json:"chat"`
	Text            string      `json:"text"`
	Caption         string      `json:"caption"`
	Photo           []tgPhotoSz `json:"photo"`
}

type tgUser struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
}

type tgChat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

type tgPhotoSz struct {
	FileID string `json:"file_id"`
}

type tgCallbackQuery struct {
	ID      string     `json:"id"`
	From    *tgUser    `json:"from"`
	Message *tgMessage `json:"message"`
	Data    string     `json:"data"`
}

type authorizedTech struct {
	UserID   int
	Nombre   string
	Usuario  string
	Rol      string
	IsEnvAdm bool
}

func (b *Bot) getUpdates(ctx context.Context, offset int64) ([]tgUpdate, error) {
	var updates []tgUpdate
	params := map[string]any{
		"offset":          offset,
		"timeout":         25,
		"allowed_updates": []string{"message", "callback_query"},
	}
	err := b.callJSON(ctx, "getUpdates", params, &updates)
	return updates, err
}

func (b *Bot) handleUpdate(ctx context.Context, upd tgUpdate) {
	if upd.CallbackQuery != nil {
		b.handleCallback(ctx, upd.CallbackQuery)
		return
	}
	if upd.Message == nil || upd.Message.From == nil || upd.Message.From.IsBot {
		return
	}
	msg := upd.Message
	if msg.Chat.Type == "private" {
		b.handlePrivateMessage(ctx, msg)
		return
	}
	if msg.Chat.ID == b.groupID {
		b.handleGroupMessage(ctx, msg)
	}
}

func (b *Bot) handlePrivateMessage(ctx context.Context, msg *tgMessage) {
	text := strings.TrimSpace(msg.Text)
	if strings.HasPrefix(text, "/start") {
		parts := strings.Fields(text)
		if len(parts) < 2 || !strings.HasPrefix(parts[1], "t_") {
			_ = b.callJSON(ctx, "sendMessage", map[string]any{
				"chat_id": msg.Chat.ID,
				"text":    "Hola 👋. Para abrir soporte en tiempo real, primero crea tu ticket en el portal web de OTIC y pulsa el botón \"Abrir chat en Telegram\".\n\nTu ID de Telegram (útil si eres técnico OTIC): " + strconv.FormatInt(msg.From.ID, 10),
			}, nil)
			return
		}
		rawToken := strings.TrimPrefix(parts[1], "t_")
		if len(rawToken) < 16 {
			_ = b.callJSON(ctx, "sendMessage", map[string]any{
				"chat_id": msg.Chat.ID,
				"text":    "El enlace de ticket no es válido.",
			}, nil)
			return
		}
		tokenHash := security.HashToken(rawToken)

		var ticketID int
		var status string
		var nombre string
		var existingChatID *int64
		var topicID *int
		err := b.pool.QueryRow(ctx, `
			SELECT id_ticket, status, nombre, telegram_chat_id, telegram_topic_id
			FROM tickets
			WHERE telegram_token_hash = $1
		`, tokenHash).Scan(&ticketID, &status, &nombre, &existingChatID, &topicID)
		if err != nil {
			_ = b.callJSON(ctx, "sendMessage", map[string]any{
				"chat_id": msg.Chat.ID,
				"text":    "No se encontró un ticket activo asociado a este enlace.",
			}, nil)
			return
		}
		if existingChatID != nil && *existingChatID != msg.Chat.ID {
			_ = b.callJSON(ctx, "sendMessage", map[string]any{
				"chat_id": msg.Chat.ID,
				"text":    "Este ticket ya está vinculado a otra cuenta de Telegram.",
			}, nil)
			return
		}
		if status == "Resuelto" {
			_ = b.callJSON(ctx, "sendMessage", map[string]any{
				"chat_id": msg.Chat.ID,
				"text":    fmt.Sprintf("El Ticket #%d ya se encuentra resuelto. Si persiste el problema, crea uno nuevo en el portal web.", ticketID),
			}, nil)
			return
		}

		_, err = b.pool.Exec(ctx, `
			UPDATE tickets
			SET telegram_chat_id = $1,
			    telegram_vinculado_en = COALESCE(telegram_vinculado_en, NOW())
			WHERE id_ticket = $2
		`, msg.Chat.ID, ticketID)
		if err != nil {
			slog.Error("Error vinculando telegram_chat_id", "ticket", ticketID, "error", err)
			return
		}

		_ = b.callJSON(ctx, "sendMessage", map[string]any{
			"chat_id": msg.Chat.ID,
			"text":    fmt.Sprintf("✅ ¡Listo, %s! Tu Ticket #%d quedó conectado al equipo OTIC.\nPor favor espera un momento mientras un especialista te atiende.\nPuedes escribir detalles adicionales aquí.", nombre, ticketID),
		}, nil)

		if topicID != nil && *topicID > 0 {
			_ = b.callJSON(ctx, "sendMessage", map[string]any{
				"chat_id":           b.groupID,
				"message_thread_id": *topicID,
				"text":              fmt.Sprintf("🔗 El usuario (%s) se conectó a Telegram para el Ticket #%d.", nombre, ticketID),
			}, nil)
		}
		_, _ = b.pool.Exec(ctx, `
			INSERT INTO ticket_mensajes (ticket_id, origen, autor_nombre, mensaje)
			VALUES ($1, 'sistema', 'Sistema', 'Usuario vinculado vía Telegram')
		`, ticketID)
		return
	}

	if text == "/id" {
		_ = b.callJSON(ctx, "sendMessage", map[string]any{
			"chat_id": msg.Chat.ID,
			"text":    fmt.Sprintf("Tu ID numérico de Telegram es: %d", msg.From.ID),
		}, nil)
		return
	}

	// Reenviar mensaje del usuario hacia el Topic del ticket activo más reciente
	var ticketID int
	var nombre string
	var topicID *int
	err := b.pool.QueryRow(ctx, `
		SELECT id_ticket, nombre, telegram_topic_id
		FROM tickets
		WHERE telegram_chat_id = $1 AND status <> 'Resuelto'
		ORDER BY fecha_creacion DESC
		LIMIT 1
	`, msg.Chat.ID).Scan(&ticketID, &nombre, &topicID)
	if err != nil {
		_ = b.callJSON(ctx, "sendMessage", map[string]any{
			"chat_id": msg.Chat.ID,
			"text":    "No tienes un ticket abierto vinculado. Crea uno en el portal web OTIC para iniciar la atención.",
		}, nil)
		return
	}

	content := text
	if content == "" && msg.Caption != "" {
		content = msg.Caption
	}
	if content == "" && len(msg.Photo) > 0 {
		content = "[Imagen enviada por el usuario]"
	}
	if content == "" {
		return
	}
	if len(content) > 2000 {
		content = content[:2000]
	}

	_, _ = b.pool.Exec(ctx, `
		INSERT INTO ticket_mensajes (ticket_id, origen, autor_nombre, mensaje, telegram_message_id)
		VALUES ($1, 'usuario', $2, $3, $4)
	`, ticketID, nombre, content, msg.MessageID)

	fwdPayload := map[string]any{
		"chat_id": b.groupID,
	}
	if topicID != nil && *topicID > 0 {
		fwdPayload["message_thread_id"] = *topicID
	}
	if len(msg.Photo) > 0 {
		fwdPayload["from_chat_id"] = msg.Chat.ID
		fwdPayload["message_id"] = msg.MessageID
		_ = b.callJSON(ctx, "copyMessage", fwdPayload, nil)
		return
	}
	fwdPayload["text"] = fmt.Sprintf("👤 %s (#%d): %s", nombre, ticketID, content)
	_ = b.callJSON(ctx, "sendMessage", fwdPayload, nil)
}

func (b *Bot) handleGroupMessage(ctx context.Context, msg *tgMessage) {
	if msg.MessageThreadID <= 0 {
		return
	}
	var ticketID int
	var status string
	var userChatID *int64
	err := b.pool.QueryRow(ctx, `
		SELECT id_ticket, status, telegram_chat_id
		FROM tickets
		WHERE telegram_topic_id = $1
		LIMIT 1
	`, msg.MessageThreadID).Scan(&ticketID, &status, &userChatID)
	if err != nil {
		return
	}

	tech := b.authorizeTelegramTech(ctx, msg.From.ID)
	if tech == nil {
		_ = b.callJSON(ctx, "sendMessage", map[string]any{
			"chat_id":           b.groupID,
			"message_thread_id": msg.MessageThreadID,
			"text":              "⛔ Tu ID de Telegram no está autorizado/vinculado a un usuario activo en el sistema. Pide al Administrador que lo registre en el panel (usa /id en privado con el bot).",
		}, nil)
		return
	}

	text := strings.TrimSpace(msg.Text)
	if strings.HasPrefix(text, "/resolver") {
		solucion := strings.TrimSpace(strings.TrimPrefix(text, "/resolver"))
		if solucion == "" {
			_ = b.callJSON(ctx, "sendMessage", map[string]any{
				"chat_id":           b.groupID,
				"message_thread_id": msg.MessageThreadID,
				"text":              "Indica la solución aplicada. Ejemplo:\n/resolver Se reemplazó cable de red y se restableció conectividad.",
			}, nil)
			return
		}
		if len(solucion) > 2000 {
			solucion = solucion[:2000]
		}
		var errUpd error
		if tech.UserID > 0 {
			_, errUpd = b.pool.Exec(ctx, `
				UPDATE tickets
				SET status = 'Resuelto',
				    solucion = $1,
				    atendido_por_id = $2,
				    atendido_por = $3,
				    fecha_resolucion = NOW()
				WHERE id_ticket = $4 AND status <> 'Resuelto'
			`, solucion, tech.UserID, tech.Nombre, ticketID)
		} else {
			_, errUpd = b.pool.Exec(ctx, `
				UPDATE tickets
				SET status = 'Resuelto',
				    solucion = $1,
				    atendido_por = $2,
				    fecha_resolucion = NOW()
				WHERE id_ticket = $3 AND status <> 'Resuelto'
			`, solucion, tech.Nombre, ticketID)
		}
		if errUpd != nil {
			slog.Error("Error resolviendo ticket vía Telegram", "ticket", ticketID, "error", errUpd)
			return
		}
		b.auditTelegram(ctx, tech, "ticket_resuelto_telegram", ticketID, solucion)
		b.NotifyResolved(ctx, ticketID, tech.Nombre, solucion)
		return
	}

	if status == "Resuelto" {
		return
	}

	content := text
	if content == "" && msg.Caption != "" {
		content = msg.Caption
	}
	if content == "" && len(msg.Photo) > 0 {
		content = "[Imagen enviada por soporte]"
	}
	if content == "" {
		return
	}
	if len(content) > 2000 {
		content = content[:2000]
	}

	var autorID *int
	if tech.UserID > 0 {
		autorID = &tech.UserID
	}
	_, _ = b.pool.Exec(ctx, `
		INSERT INTO ticket_mensajes (ticket_id, origen, autor_id, autor_nombre, mensaje, telegram_message_id)
		VALUES ($1, 'tecnico', $2, $3, $4, $5)
	`, ticketID, autorID, tech.Nombre, content, msg.MessageID)

	if userChatID == nil || *userChatID == 0 {
		_ = b.callJSON(ctx, "sendMessage", map[string]any{
			"chat_id":           b.groupID,
			"message_thread_id": msg.MessageThreadID,
			"text":              "ℹ️ Mensaje guardado en el historial, pero el usuario aún no ha abierto el enlace de Telegram.",
		}, nil)
		return
	}

	if len(msg.Photo) > 0 {
		_ = b.callJSON(ctx, "copyMessage", map[string]any{
			"chat_id":      *userChatID,
			"from_chat_id": b.groupID,
			"message_id":   msg.MessageID,
		}, nil)
		return
	}
	_ = b.callJSON(ctx, "sendMessage", map[string]any{
		"chat_id": *userChatID,
		"text":    fmt.Sprintf("💻 %s (OTIC): %s", tech.Nombre, content),
	}, nil)
}

func (b *Bot) handleCallback(ctx context.Context, cq *tgCallbackQuery) {
	if cq.From == nil || cq.Data == "" {
		return
	}
	tech := b.authorizeTelegramTech(ctx, cq.From.ID)
	if tech == nil {
		b.answerCallback(ctx, cq.ID, "⛔ No autorizado. Registra tu Telegram ID en el panel.", true)
		return
	}

	parts := strings.SplitN(cq.Data, ":", 2)
	if len(parts) != 2 {
		b.answerCallback(ctx, cq.ID, "Acción inválida", true)
		return
	}
	ticketID, err := strconv.Atoi(parts[1])
	if err != nil || ticketID <= 0 {
		b.answerCallback(ctx, cq.ID, "ID de ticket inválido", true)
		return
	}

	switch parts[0] {
	case "take":
		var resRows int64
		if tech.UserID > 0 {
			ct, err := b.pool.Exec(ctx, `
				UPDATE tickets
				SET status = 'En proceso',
				    fecha_en_proceso = COALESCE(fecha_en_proceso, NOW()),
				    atendido_por_id = $1,
				    atendido_por = $2
				WHERE id_ticket = $3 AND status <> 'Resuelto'
			`, tech.UserID, tech.Nombre, ticketID)
			if err == nil {
				resRows = ct.RowsAffected()
			}
		} else {
			ct, err := b.pool.Exec(ctx, `
				UPDATE tickets
				SET status = 'En proceso',
				    fecha_en_proceso = COALESCE(fecha_en_proceso, NOW()),
				    atendido_por = $1
				WHERE id_ticket = $2 AND status <> 'Resuelto'
			`, tech.Nombre, ticketID)
			if err == nil {
				resRows = ct.RowsAffected()
			}
		}
		if resRows == 0 {
			b.answerCallback(ctx, cq.ID, "El ticket ya fue resuelto o no existe.", true)
			return
		}
		b.answerCallback(ctx, cq.ID, fmt.Sprintf("Ticket #%d asignado a %s", ticketID, tech.Nombre), false)
		b.auditTelegram(ctx, tech, "ticket_tomado_telegram", ticketID, "")

		var chatID *int64
		var topicID *int
		_ = b.pool.QueryRow(ctx, `SELECT telegram_chat_id, telegram_topic_id FROM tickets WHERE id_ticket = $1`, ticketID).Scan(&chatID, &topicID)
		if topicID != nil && *topicID > 0 {
			_ = b.callJSON(ctx, "sendMessage", map[string]any{
				"chat_id":           b.groupID,
				"message_thread_id": *topicID,
				"text":              fmt.Sprintf("🟡 %s tomó el Ticket #%d (En proceso).", tech.Nombre, ticketID),
			}, nil)
		}
		if chatID != nil && *chatID != 0 {
			_ = b.callJSON(ctx, "sendMessage", map[string]any{
				"chat_id": *chatID,
				"text":    fmt.Sprintf("🟡 %s (OTIC) está atendiendo tu Ticket #%d.", tech.Nombre, ticketID),
			}, nil)
		}
	case "resolve_prompt":
		b.answerCallback(ctx, cq.ID, "Usa /resolver <solución> dentro del tema.", false)
		var topicID *int
		_ = b.pool.QueryRow(ctx, `SELECT telegram_topic_id FROM tickets WHERE id_ticket = $1`, ticketID).Scan(&topicID)
		payload := map[string]any{
			"chat_id": b.groupID,
			"text":    fmt.Sprintf("Para cerrar el Ticket #%d documentando el trabajo, escribe:\n/resolver <descripción de la solución>", ticketID),
		}
		if topicID != nil && *topicID > 0 {
			payload["message_thread_id"] = *topicID
		}
		_ = b.callJSON(ctx, "sendMessage", payload, nil)
	default:
		b.answerCallback(ctx, cq.ID, "Acción desconocida", true)
	}
}

func (b *Bot) authorizeTelegramTech(ctx context.Context, tgUserID int64) *authorizedTech {
	if tgUserID == 0 {
		return nil
	}
	var t authorizedTech
	err := b.pool.QueryRow(ctx, `
		SELECT id, nombre_completo, usuario, rol
		FROM usuarios
		WHERE telegram_user_id = $1 AND activo = TRUE AND eliminado_en IS NULL
	`, tgUserID).Scan(&t.UserID, &t.Nombre, &t.Usuario, &t.Rol)
	if err == nil {
		return &t
	}
	if _, ok := b.adminIDs[tgUserID]; ok {
		return &authorizedTech{Nombre: "Administrador OTIC", Usuario: "telegram_admin", Rol: "admin", IsEnvAdm: true}
	}
	return nil
}

func (b *Bot) auditTelegram(ctx context.Context, tech *authorizedTech, accion string, ticketID int, extra string) {
	detail, _ := json.Marshal(map[string]any{"ticket_id": ticketID, "detalle": extra})
	var actorID *int
	if tech.UserID > 0 {
		actorID = &tech.UserID
	}
	_, _ = b.pool.Exec(ctx, `
		INSERT INTO auditoria (actor_id, actor_usuario, accion, detalle, ip)
		VALUES ($1, $2, $3, $4, 'telegram')
	`, actorID, tech.Usuario, accion, detail)
}

func (b *Bot) answerCallback(ctx context.Context, id, text string, alert bool) {
	_ = b.callJSON(ctx, "answerCallbackQuery", map[string]any{
		"callback_query_id": id,
		"text":              text,
		"show_alert":        alert,
	}, nil)
}

func (b *Bot) callJSON(ctx context.Context, method string, params map[string]any, out any) error {
	var body io.Reader
	if params != nil {
		buf, err := json.Marshal(params)
		if err != nil {
			return err
		}
		body = bytes.NewReader(buf)
	}
	url := fmt.Sprintf("https://api.telegram.org/bot%s/%s", b.token, method)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, body)
	if err != nil {
		return err
	}
	if params != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := b.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var envelope struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		Description string          `json:"description"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&envelope); err != nil {
		return err
	}
	if !envelope.OK {
		return fmt.Errorf("telegram %s error: %s", method, envelope.Description)
	}
	if out != nil && len(envelope.Result) > 0 {
		return json.Unmarshal(envelope.Result, out)
	}
	return nil
}

func (b *Bot) sendPhoto(ctx context.Context, chatID int64, topicID int, filePath, caption string) error {
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("chat_id", strconv.FormatInt(chatID, 10))
	if topicID > 0 {
		_ = mw.WriteField("message_thread_id", strconv.Itoa(topicID))
	}
	if caption != "" {
		_ = mw.WriteField("caption", caption)
	}
	fw, err := mw.CreateFormFile("photo", filepath.Base(filePath))
	if err != nil {
		return err
	}
	if _, err := io.Copy(fw, io.LimitReader(f, security.MaxUploadBytes)); err != nil {
		return err
	}
	if err := mw.Close(); err != nil {
		return err
	}

	url := fmt.Sprintf("https://api.telegram.org/bot%s/sendPhoto", b.token)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := b.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var envelope struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&envelope); err != nil {
		return err
	}
	if !envelope.OK {
		return fmt.Errorf("telegram sendPhoto error: %s", envelope.Description)
	}
	return nil
}

func nonEmpty(s, fallback string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return fallback
	}
	return s
}
