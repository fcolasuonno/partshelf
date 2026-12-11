package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/draw"
	"partshelf/internal/domain"
	"partshelf/internal/repository"
)

type MediaService struct {
	mediaDir string
	repo     *repository.AttachmentRepo
}

func NewMediaService(mediaDir string, repo *repository.AttachmentRepo) *MediaService {
	return &MediaService{mediaDir: mediaDir, repo: repo}
}

func (s *MediaService) SaveUpload(
	ctx context.Context,
	entityType string,
	entityID int64,
	kind string,
	filename string,
	mimeType string,
	r io.Reader,
	isPrimary bool,
) (*domain.Attachment, error) {
	if kind == "" {
		kind = inferKind(filename, mimeType)
	}
	if mimeType == "" {
		mimeType = mime.TypeByExtension(filepath.Ext(filename))
		if mimeType == "" {
			mimeType = "application/octet-stream"
		}
	}

	subDir := filepath.Join(entityType, fmt.Sprintf("%d", entityID))
	absDir := filepath.Join(s.mediaDir, subDir)
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return nil, err
	}

	safeName := sanitizeFilename(filename)
	token := randToken(4)
	storedName := token + "_" + safeName
	relPath := filepath.ToSlash(filepath.Join(subDir, storedName))
	absPath := filepath.Join(s.mediaDir, relPath)

	f, err := os.Create(absPath)
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(f, r); err != nil {
		_ = f.Close()
		_ = os.Remove(absPath)
		return nil, err
	}
	_ = f.Close()

	thumbRel := ""
	if kind == "image" {
		thumbName := token + "_thumb.png"
		thumbRelCandidate := filepath.ToSlash(filepath.Join(subDir, thumbName))
		if err := generateThumb(absPath, filepath.Join(s.mediaDir, thumbRelCandidate), 320); err == nil {
			thumbRel = thumbRelCandidate
		} else {
			thumbRel = relPath
		}
	}

	att := &domain.Attachment{
		EntityType: entityType,
		EntityID:   entityID,
		Kind:       kind,
		Filename:   filepath.Base(filename),
		RelPath:    relPath,
		ThumbPath:  thumbRel,
		MimeType:   mimeType,
		IsPrimary:  isPrimary,
	}
	if err := s.repo.Create(ctx, nil, att); err != nil {
		_ = os.Remove(absPath)
		return nil, err
	}
	return att, nil
}

func (s *MediaService) ImportLocalFile(ctx context.Context, entityType string, entityID int64, srcPath string, isPrimary bool) (*domain.Attachment, error) {
	f, err := os.Open(srcPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return s.SaveUpload(ctx, entityType, entityID, "", filepath.Base(srcPath), "", f, isPrimary)
}

func (s *MediaService) Delete(ctx context.Context, id int64) error {
	att, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, nil, id); err != nil {
		return err
	}
	if att.RelPath != "" {
		_ = os.Remove(filepath.Join(s.mediaDir, filepath.FromSlash(att.RelPath)))
	}
	if att.ThumbPath != "" && att.ThumbPath != att.RelPath {
		_ = os.Remove(filepath.Join(s.mediaDir, filepath.FromSlash(att.ThumbPath)))
	}
	return nil
}

func generateThumb(srcPath, dstPath string, maxDim int) error {
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer f.Close()

	srcImg, _, err := image.Decode(f)
	if err != nil {
		return err
	}

	b := srcImg.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return fmt.Errorf("empty image")
	}

	newW, newH := w, h
	if w > maxDim || h > maxDim {
		if w >= h {
			newW = maxDim
			newH = h * maxDim / w
		} else {
			newH = maxDim
			newW = w * maxDim / h
		}
	}
	if newW < 1 {
		newW = 1
	}
	if newH < 1 {
		newH = 1
	}

	dst := image.NewRGBA(image.Rect(0, 0, newW, newH))
	draw.BiLinear.Scale(dst, dst.Bounds(), srcImg, b, draw.Over, nil)

	out, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer out.Close()
	return png.Encode(out, dst)
}

func inferKind(filename, mimeType string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	if strings.HasPrefix(mimeType, "image/") || ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".gif" || ext == ".webp" {
		return "image"
	}
	if ext == ".pdf" || strings.Contains(strings.ToLower(filename), "datasheet") {
		return "datasheet"
	}
	return "document"
}

func sanitizeFilename(name string) string {
	base := filepath.Base(name)
	var b strings.Builder
	for _, r := range base {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	res := b.String()
	if res == "" {
		return "file"
	}
	return res
}

func randToken(n int) string {
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}
