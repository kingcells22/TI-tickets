(function () {
  const { el, clear, api, fmtDateTime } = window.OTIC;

  const form = document.getElementById("ticketForm");
  const submitBtn = document.getElementById("submitBtn");
  const formError = document.getElementById("formError");
  const confirmBox = document.getElementById("confirmBox");
  const adjuntoInput = document.getElementById("adjunto");
  const previewImg = document.getElementById("previewImg");

  let redirectTimer = null;
  let isAdminPreview = false;

  // Activa banner de simulación SOLO si se pide ?preview=1 y el usuario autenticado es admin
  (async function checkPreviewMode() {
    const params = new URLSearchParams(window.location.search);
    if (params.get("preview") !== "1") return;
    try {
      const me = await api("/api/auth/me");
      if (me && me.rol === "admin" && !me.debe_cambiar_clave) {
        isAdminPreview = true;
        document.getElementById("previewBanner").classList.remove("hidden");
        document.getElementById("submitBtn").textContent = "Simular Envío de Ticket";
      }
    } catch (_) {
      // No es admin autenticado; funciona como portal normal
    }
  })();

  adjuntoInput.addEventListener("change", () => {
    const file = adjuntoInput.files && adjuntoInput.files[0];
    if (!file) {
      previewImg.classList.add("hidden");
      previewImg.removeAttribute("src");
      return;
    }
    if (file.size > 5 * 1024 * 1024) {
      formError.textContent = "La imagen supera el máximo de 5 MB.";
      adjuntoInput.value = "";
      previewImg.classList.add("hidden");
      return;
    }
    if (!["image/png", "image/jpeg", "image/webp"].includes(file.type)) {
      formError.textContent = "Solo se permiten imágenes PNG, JPEG o WebP.";
      adjuntoInput.value = "";
      previewImg.classList.add("hidden");
      return;
    }
    formError.textContent = "";
    const url = URL.createObjectURL(file);
    previewImg.src = url;
    previewImg.classList.remove("hidden");
  });

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    formError.textContent = "";
    clear(confirmBox);
    confirmBox.classList.add("hidden");
    if (redirectTimer) clearInterval(redirectTimer);

    const nombre = document.getElementById("nombre").value.trim();
    const oficina = document.getElementById("oficina").value.trim();
    const centro = document.getElementById("centro").value.trim();
    const cargo = document.getElementById("cargo").value.trim();
    const categoria = document.getElementById("categoria").value;
    const falla = document.getElementById("falla").value.trim();

    if (!nombre || !oficina || !centro || !cargo || !categoria || !falla) {
      formError.textContent = "Por favor completa todos los campos obligatorios marcados con *.";
      return;
    }

    if (isAdminPreview) {
      form.classList.add("hidden");
      confirmBox.appendChild(el("div", { style: "color:#ffe08a;font-weight:700;font-size:16px;", text: "SIMULACIÓN — Así vería el usuario su confirmación" }));
      confirmBox.appendChild(el("div", { class: "ticket-id", text: "Ticket #999 (Ejemplo)" }));
      confirmBox.appendChild(el("div", { class: "hint", text: `Centro: ${centro} · Oficina: ${oficina} · Categoría: ${categoria}` }));
      confirmBox.appendChild(el("p", { class: "hint", text: "En el uso real, aquí aparece el botón directo a Telegram, su código QR y una redirección automática cancelable en 6 segundos. No se guardó ningún dato ni se notificó al grupo OTIC." }));
      confirmBox.appendChild(el("div", { class: "btn-row" }, [
        el("button", {
          type: "button",
          class: "btn btn-secondary btn-sm",
          text: "Probar de nuevo",
          onclick: () => {
            form.reset();
            previewImg.classList.add("hidden");
            confirmBox.classList.add("hidden");
            form.classList.remove("hidden");
          }
        }),
        el("a", { href: "panel-admin.html", class: "btn btn-primary btn-sm", text: "Volver al Panel Admin" })
      ]));
      confirmBox.classList.remove("hidden");
      return;
    }

    const fd = new FormData();
    fd.append("nombre", nombre);
    fd.append("oficina", oficina);
    fd.append("centro", centro);
    fd.append("cargo", cargo);
    fd.append("categoria", categoria);
    fd.append("falla", falla);
    if (adjuntoInput.files && adjuntoInput.files[0]) {
      fd.append("adjunto", adjuntoInput.files[0]);
    }

    submitBtn.disabled = true;
    submitBtn.textContent = "Enviando...";

    try {
      const data = await api("/api/tickets/create", { method: "POST", body: fd });
      form.classList.add("hidden");

      confirmBox.appendChild(el("div", { style: "color:#6be088;font-weight:700;font-size:17px;", text: "✓ ¡Ticket registrado exitosamente!" }));
      confirmBox.appendChild(el("div", { class: "ticket-id", text: "Ticket #" + data.id_ticket }));
      confirmBox.appendChild(el("div", { class: "hint", text: "Fecha: " + fmtDateTime(data.fecha_creacion) + " · Estado: " + data.status }));

      if (data.telegram_enabled && data.telegram_url) {
        const countdownEl = el("div", { class: "ok-text", text: "Redirigiendo a Telegram en 6 segundos para esperar atención..." });
        confirmBox.appendChild(el("p", { class: "hint", text: "El equipo OTIC ya recibió la alerta. Abre Telegram (PC o móvil) y pulsa INICIAR en el bot para comunicarte en tiempo real." }));
        if (data.telegram_qr_url) {
          confirmBox.appendChild(el("img", { src: data.telegram_qr_url, alt: "QR Telegram", class: "qr-img" }));
        }
        const openBtn = el("a", {
          href: data.telegram_url,
          target: "_blank",
          rel: "noopener noreferrer",
          class: "btn btn-telegram btn-lg",
          text: "Abrir chat en Telegram"
        });
        const cancelBtn = el("button", {
          type: "button",
          class: "btn btn-ghost",
          text: "Quedarme aquí",
          onclick: () => {
            if (redirectTimer) { clearInterval(redirectTimer); redirectTimer = null; }
            countdownEl.textContent = "Puedes abrir Telegram en cualquier momento usando el botón o escaneando el QR.";
          }
        });
        confirmBox.appendChild(el("div", { class: "btn-row" }, [openBtn, cancelBtn]));
        confirmBox.appendChild(countdownEl);

        let secs = 6;
        redirectTimer = setInterval(() => {
          secs -= 1;
          if (secs <= 0) {
            clearInterval(redirectTimer);
            redirectTimer = null;
            window.location.href = data.telegram_url;
          } else {
            countdownEl.textContent = `Redirigiendo a Telegram en ${secs} segundos...`;
          }
        }, 1000);
      } else {
        confirmBox.appendChild(el("p", {
          class: "hint",
          text: "Conserva tu número de ticket para seguimiento. El bot de Telegram aún no está configurado en este entorno."
        }));
      }

      confirmBox.appendChild(el("div", { class: "btn-row" }, [
        el("button", {
          type: "button",
          class: "btn btn-secondary btn-sm",
          text: "Crear otro ticket",
          onclick: () => {
            if (redirectTimer) clearInterval(redirectTimer);
            form.reset();
            previewImg.classList.add("hidden");
            confirmBox.classList.add("hidden");
            form.classList.remove("hidden");
          }
        }),
        el("a", { href: "index.html", class: "btn btn-ghost btn-sm", text: "Inicio" })
      ]));
      confirmBox.classList.remove("hidden");
    } catch (err) {
      formError.textContent = err.message || "Error al crear el ticket.";
    } finally {
      submitBtn.disabled = false;
      submitBtn.textContent = "Crear Ticket";
    }
  });
})();
