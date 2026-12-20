package security

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"unicode"

	"golang.org/x/crypto/argon2"
)

const (
	argonMemory      = 32 * 1024 // 32 MiB — seguro y compatible con contenedores con RAM limitada
	argonIterations  = 2
	argonParallelism = 1
	argonSaltLen     = 16
	argonKeyLen      = 32
	allowedSpecials  = ".*/-+"
)

// Limita hashes simultáneos para que un pico de logins no dispare la RAM del contenedor
var argonSem = make(chan struct{}, 2)

func HashPassword(password string) (string, error) {
	argonSem <- struct{}{}
	defer func() { <-argonSem }()

	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, argonIterations, argonMemory, argonParallelism, argonKeyLen)
	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Hash := base64.RawStdEncoding.EncodeToString(hash)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonIterations, argonParallelism, b64Salt, b64Hash), nil
}

func VerifyPassword(encodedHash, password string) (bool, error) {
	argonSem <- struct{}{}
	defer func() { <-argonSem }()

	parts := strings.Split(encodedHash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("formato de hash invalido")
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errors.New("version argon2 no soportada")
	}
	var memory uint32
	var iterations uint32
	var parallelism uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &parallelism); err != nil {
		return false, errors.New("parametros argon2 invalidos")
	}
	// Protección contra parámetros maliciosos en BD
	if memory < 8*1024 || memory > 256*1024 || iterations < 1 || iterations > 10 || parallelism < 1 || parallelism > 8 {
		return false, errors.New("parametros argon2 fuera de rango")
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, err
	}
	expectedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, err
	}
	computed := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, uint32(len(expectedHash)))
	return subtle.ConstantTimeCompare(expectedHash, computed) == 1, nil
}

// ValidatePasswordPolicy valida la política de contraseñas acordada:
// longitud mínima (default 10), >=1 mayúscula, >=1 minúscula, >=1 dígito y >=1 especial.
// Si strictSymbols=true, solo admite letras, números y .*/-+
func ValidatePasswordPolicy(password string, minLen int, strictSymbols bool) error {
	if len(password) < minLen {
		return fmt.Errorf("la contraseña debe tener al menos %d caracteres", minLen)
	}
	if len(password) > 128 {
		return errors.New("la contraseña no puede superar 128 caracteres")
	}
	var hasUpper, hasLower, hasDigit, hasSpecial bool
	for _, r := range password {
		switch {
		case unicode.IsUpper(r) && r < 128:
			hasUpper = true
		case unicode.IsLower(r) && r < 128:
			hasLower = true
		case unicode.IsDigit(r) && r < 128:
			hasDigit = true
		case strings.ContainsRune(allowedSpecials, r):
			hasSpecial = true
		case !strictSymbols && unicode.IsPunct(r) && r < 128:
			hasSpecial = true
		case !strictSymbols && unicode.IsSymbol(r) && r < 128:
			hasSpecial = true
		default:
			if strictSymbols {
				return fmt.Errorf("carácter no permitido; solo se admiten letras, números y %s", allowedSpecials)
			}
			if unicode.IsControl(r) {
				return errors.New("la contraseña contiene caracteres de control no válidos")
			}
		}
	}
	if !hasUpper {
		return errors.New("la contraseña debe incluir al menos una letra mayúscula")
	}
	if !hasLower {
		return errors.New("la contraseña debe incluir al menos una letra minúscula")
	}
	if !hasDigit {
		return errors.New("la contraseña debe incluir al menos un número")
	}
	if !hasSpecial {
		return fmt.Errorf("la contraseña debe incluir al menos un carácter especial (%s)", allowedSpecials)
	}
	return nil
}

// GenerateTempPassword genera una clave temporal aleatoria criptográfica única de 14 caracteres
// que cumple automáticamente con la política estricta.
func GenerateTempPassword(length int) (string, error) {
	if length < 12 {
		length = 14
	}
	const (
		uppers = "ABCDEFGHJKLMNPQRSTUVWXYZ"
		lowers = "abcdefghijkmnopqrstuvwxyz"
		digits = "23456789"
		specs  = allowedSpecials
		all    = uppers + lowers + digits + specs
	)
	out := make([]byte, length)
	sets := []string{uppers, lowers, digits, specs}
	for i, s := range sets {
		c, err := randChar(s)
		if err != nil {
			return "", err
		}
		out[i] = c
	}
	for i := len(sets); i < length; i++ {
		c, err := randChar(all)
		if err != nil {
			return "", err
		}
		out[i] = c
	}
	// Fisher-Yates shuffle usando crypto/rand
	for i := length - 1; i > 0; i-- {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return "", err
		}
		j := int(n.Int64())
		out[i], out[j] = out[j], out[i]
	}
	return string(out), nil
}

func randChar(charset string) (byte, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
	if err != nil {
		return 0, err
	}
	return charset[n.Int64()], nil
}
