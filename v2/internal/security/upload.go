package security

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"

	"golang.org/x/image/webp"
)

const (
	MaxUploadBytes  = 5 * 1024 * 1024 // 5 MB máximo por captura
	maxImageWidth   = 4096
	maxImageHeight  = 4096
	maxImagePixels  = 12_000_000
)

type SavedImage struct {
	StorageName string
	MimeType    string
	SizeBytes   int
	FullPath    string
}

// ValidateAndSaveImage lee la imagen, comprueba magic bytes, dimensiones anti-bomba,
// la decodifica y re-codifica (eliminando metadatos EXIF/GPS y payloads incrustados),
// verifica cuota total de disco y la guarda fuera de static con nombre aleatorio UUID.
func ValidateAndSaveImage(r io.Reader, uploadDir string, maxTotalBytes int64) (*SavedImage, error) {
	if err := os.MkdirAll(uploadDir, 0o700); err != nil {
		return nil, err
	}

	raw, err := io.ReadAll(io.LimitReader(r, MaxUploadBytes+1))
	if err != nil {
		return nil, errors.New("no se pudo leer el archivo adjunto")
	}
	if len(raw) == 0 {
		return nil, errors.New("el archivo adjunto está vacío")
	}
	if len(raw) > MaxUploadBytes {
		return nil, errors.New("la imagen supera el tamaño máximo permitido (5 MB)")
	}

	sniff := http.DetectContentType(raw)
	isWebP := len(raw) >= 12 && string(raw[0:4]) == "RIFF" && string(raw[8:12]) == "WEBP"
	var img image.Image
	var cfg image.Config
	outExt := ".png"
	outMime := "image/png"

	switch {
	case sniff == "image/png":
		cfg, err = png.DecodeConfig(bytes.NewReader(raw))
		if err != nil || !validDimensions(cfg) {
			return nil, errors.New("imagen PNG inválida o dimensiones excesivas")
		}
		img, err = png.Decode(bytes.NewReader(raw))
		outExt = ".png"
		outMime = "image/png"
	case sniff == "image/jpeg":
		cfg, err = jpeg.DecodeConfig(bytes.NewReader(raw))
		if err != nil || !validDimensions(cfg) {
			return nil, errors.New("imagen JPEG inválida o dimensiones excesivas")
		}
		img, err = jpeg.Decode(bytes.NewReader(raw))
		outExt = ".jpg"
		outMime = "image/jpeg"
	case isWebP:
		cfg, err = webp.DecodeConfig(bytes.NewReader(raw))
		if err != nil || !validDimensions(cfg) {
			return nil, errors.New("imagen WebP inválida o dimensiones excesivas")
		}
		img, err = webp.Decode(bytes.NewReader(raw))
		outExt = ".png"
		outMime = "image/png"
	default:
		return nil, errors.New("formato no permitido; solo se aceptan capturas PNG, JPEG o WebP")
	}
	if err != nil || img == nil {
		return nil, errors.New("la imagen está dañada o no se pudo procesar")
	}

	var outBuf bytes.Buffer
	if outMime == "image/jpeg" {
		err = jpeg.Encode(&outBuf, img, &jpeg.Options{Quality: 86})
	} else {
		err = png.Encode(&outBuf, img)
	}
	if err != nil {
		return nil, fmt.Errorf("error sanitizando la imagen: %w", err)
	}
	cleanBytes := outBuf.Bytes()
	if len(cleanBytes) > MaxUploadBytes {
		// Reintento como JPEG si el PNG re-codificado superó 5 MB
		outBuf.Reset()
		if err := jpeg.Encode(&outBuf, img, &jpeg.Options{Quality: 82}); err != nil {
			return nil, errors.New("error comprimiendo la captura")
		}
		cleanBytes = outBuf.Bytes()
		outExt = ".jpg"
		outMime = "image/jpeg"
		if len(cleanBytes) > MaxUploadBytes {
			return nil, errors.New("la imagen procesada sigue superando 5 MB")
		}
	}

	// Verifica cuota total de disco para evitar llenar el servidor
	currentBytes, err := dirSize(uploadDir)
	if err == nil && currentBytes+int64(len(cleanBytes)) > maxTotalBytes {
		return nil, errors.New("límite de almacenamiento de capturas alcanzado; contacte al Administrador")
	}

	randBytes := make([]byte, 16)
	if _, err := rand.Read(randBytes); err != nil {
		return nil, err
	}
	storageName := hex.EncodeToString(randBytes) + outExt
	fullPath := filepath.Join(uploadDir, filepath.Base(storageName))
	if err := os.WriteFile(fullPath, cleanBytes, 0o600); err != nil {
		return nil, err
	}

	return &SavedImage{
		StorageName: storageName,
		MimeType:    outMime,
		SizeBytes:   len(cleanBytes),
		FullPath:    fullPath,
	}, nil
}

func validDimensions(cfg image.Config) bool {
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return false
	}
	if cfg.Width > maxImageWidth || cfg.Height > maxImageHeight {
		return false
	}
	return int64(cfg.Width)*int64(cfg.Height) <= maxImagePixels
}

func dirSize(dir string) (int64, error) {
	var total int64
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		total += info.Size()
		return nil
	})
	return total, err
}
