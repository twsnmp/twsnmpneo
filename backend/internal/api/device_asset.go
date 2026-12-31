package api

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
)

const (
	maxDeviceImageBytes = 10 * 1024 * 1024 // 10 MB
	maxDeviceImageWidth = 1200
)

var (
	svgScriptRe    = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`)
	svgEventAttrRe = regexp.MustCompile(`(?i)\s+on[a-z]+\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`)
	svgJSURIRe     = regexp.MustCompile(`(?i)(href|xlink:href)\s*=\s*["']\s*(javascript:|data:text/html|https?://)[^"']*["']`)
	svgTagRe       = regexp.MustCompile(`(?is)<svg\b([^>]*)>`)
	svgViewBoxRe   = regexp.MustCompile(`(?i)viewBox\s*=\s*["']\s*[\d.\-]+\s+[\d.\-]+\s+([\d.]+)\s+([\d.]+)\s*["']`)
	svgWidthRe     = regexp.MustCompile(`(?i)\bwidth\s*=`)
	svgHeightRe    = regexp.MustCompile(`(?i)\bheight\s*=`)
)

// SanitizeSVG strips potentially dangerous script/event/external-reference constructs
// and ensures width/height attributes exist so p5.loadImage renders reliably.
func SanitizeSVG(raw []byte) ([]byte, error) {
	s := string(raw)
	if !strings.Contains(strings.ToLower(s), "<svg") {
		return nil, fmt.Errorf("invalid SVG: missing <svg> element")
	}
	s = svgScriptRe.ReplaceAllString(s, "")
	s = svgEventAttrRe.ReplaceAllString(s, "")
	s = svgJSURIRe.ReplaceAllString(s, "")

	// Ensure width and height attributes exist on root <svg> using viewBox if missing
	s = svgTagRe.ReplaceAllStringFunc(s, func(tag string) string {
		hasW := svgWidthRe.MatchString(tag)
		hasH := svgHeightRe.MatchString(tag)
		if hasW && hasH {
			return tag
		}
		w, h := "800", "100"
		if m := svgViewBoxRe.FindStringSubmatch(tag); len(m) == 3 {
			w, h = m[1], m[2]
		}
		attrs := ""
		if !hasW {
			attrs += fmt.Sprintf(` width="%s"`, w)
		}
		if !hasH {
			attrs += fmt.Sprintf(` height="%s"`, h)
		}
		return tag[:len(tag)-1] + attrs + ">"
	})
	return []byte(s), nil
}

// resizeImageNearest downscales an image to targetWidth preserving aspect ratio.
func resizeImageNearest(src image.Image, targetWidth int) image.Image {
	b := src.Bounds()
	srcW := b.Dx()
	srcH := b.Dy()
	if srcW <= targetWidth || srcW <= 0 || srcH <= 0 {
		return src
	}
	targetHeight := int(float64(srcH) * float64(targetWidth) / float64(srcW))
	if targetHeight < 1 {
		targetHeight = 1
	}
	dst := image.NewNRGBA(image.Rect(0, 0, targetWidth, targetHeight))
	for y := 0; y < targetHeight; y++ {
		sy := b.Min.Y + (y * srcH / targetHeight)
		for x := 0; x < targetWidth; x++ {
			sx := b.Min.X + (x * srcW / targetWidth)
			dst.Set(x, y, src.At(sx, sy))
		}
	}
	return dst
}

// DecodeDeviceImageDataURL decodes a data:image/...;base64,... URL into raw bytes and file extension.
func DecodeDeviceImageDataURL(dataURL, fallbackFilename string) ([]byte, string, error) {
	s := strings.TrimSpace(dataURL)
	if !strings.HasPrefix(s, "data:") {
		return nil, "", fmt.Errorf("invalid image data URL")
	}
	comma := strings.IndexByte(s, ',')
	if comma < 0 {
		return nil, "", fmt.Errorf("malformed data URL")
	}
	meta := strings.ToLower(s[5:comma])
	payload := s[comma+1:]
	if !strings.Contains(meta, ";base64") {
		return nil, "", fmt.Errorf("only base64 data URLs are supported")
	}
	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return nil, "", fmt.Errorf("decode base64 image: %w", err)
	}
	ext := strings.ToLower(filepath.Ext(fallbackFilename))
	switch {
	case strings.HasPrefix(meta, "image/svg+xml"):
		ext = ".svg"
	case strings.HasPrefix(meta, "image/webp"):
		ext = ".webp"
	case strings.HasPrefix(meta, "image/png"):
		ext = ".png"
	case strings.HasPrefix(meta, "image/jpeg"), strings.HasPrefix(meta, "image/jpg"):
		ext = ".jpg"
	}
	return raw, ext, nil
}

// SaveUserDeviceImageBytes validates, optimizes, and saves a user-uploaded image
// into <dataDir>/devices/images/<deviceID>.<ext>.
func SaveUserDeviceImageBytes(deviceID string, raw []byte, ext string) error {
	if !datastore.IsValidDeviceID(deviceID) {
		return fmt.Errorf("invalid device id: %q", deviceID)
	}
	if len(raw) == 0 || len(raw) > maxDeviceImageBytes {
		return fmt.Errorf("image size out of range (max %d MB)", maxDeviceImageBytes/(1024*1024))
	}
	imgDir := datastore.GetDeviceImagesDir()
	if imgDir == "" {
		return datastore.ErrDeviceCatalogDirNotSet
	}
	if err := os.MkdirAll(imgDir, 0750); err != nil {
		return err
	}

	ext = strings.ToLower(strings.TrimSpace(ext))
	var outBytes []byte
	var outExt string

	switch ext {
	case ".svg":
		sanitized, err := SanitizeSVG(raw)
		if err != nil {
			return err
		}
		outBytes = sanitized
		outExt = ".svg"
	case ".webp":
		if len(raw) < 12 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WEBP" {
			return fmt.Errorf("invalid WebP header")
		}
		outBytes = raw
		outExt = ".webp"
	case ".png", ".jpg", ".jpeg":
		img, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			return fmt.Errorf("invalid image data: %w", err)
		}
		if img.Bounds().Dx() > maxDeviceImageWidth {
			img = resizeImageNearest(img, maxDeviceImageWidth)
		} else {
			rgba := image.NewNRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
			draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
			img = rgba
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return err
		}
		outBytes = buf.Bytes()
		outExt = ".png"
	default:
		return fmt.Errorf("unsupported image format: %s", ext)
	}

	_ = datastore.DeleteUserDeviceImage(deviceID)

	dest := filepath.Join(imgDir, deviceID+outExt)
	if err := os.WriteFile(dest, outBytes, 0600); err != nil {
		return err
	}
	datastore.ReloadDeviceCatalog()
	return nil
}

// GetDeviceImageDataURL returns a data: URL for the given device ID's image, or "" if none exists.
func GetDeviceImageDataURL(deviceID string) string {
	b, ext, err := datastore.ReadDeviceImage(deviceID)
	if err != nil || len(b) == 0 {
		return ""
	}
	return encodeImageDataURL(b, ext)
}

func deviceImageContentType(ext string) string {
	switch strings.ToLower(ext) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	default:
		return "image/png"
	}
}

func encodeImageDataURL(b []byte, ext string) string {
	return fmt.Sprintf("data:%s;base64,%s", deviceImageContentType(ext), base64.StdEncoding.EncodeToString(b))
}
