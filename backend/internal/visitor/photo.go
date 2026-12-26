package visitor

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image/jpeg"

	"github.com/google/uuid"

	"github.com/pradiptac/smartgate/backend/internal/audit"
	"github.com/pradiptac/smartgate/backend/internal/database/db"
	"github.com/pradiptac/smartgate/backend/internal/outbox"
	"github.com/pradiptac/smartgate/backend/internal/rbac"
	"github.com/pradiptac/smartgate/backend/internal/storage"
)

const (
	maxPhotoBytes = 2 << 20
	// maxPhotoSide limits the memory that a small file can claim when it is decoded.
	maxPhotoSide = 2048
	photoQuality = 85
	jpegType     = "image/jpeg"
)

// redraw decodes a photo and writes it as a new file. Only the pixels survive: no place
// where it was taken, no hidden data, nothing that is not a picture.
func redraw(file []byte) ([]byte, error) {
	config, err := jpeg.DecodeConfig(bytes.NewReader(file))
	if err != nil || config.Width > maxPhotoSide || config.Height > maxPhotoSide {
		return nil, errPhoto
	}
	picture, err := jpeg.Decode(bytes.NewReader(file))
	if err != nil {
		return nil, errPhoto
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, picture, &jpeg.Options{Quality: photoQuality}); err != nil {
		return nil, fmt.Errorf("encode photo: %w", err)
	}
	return out.Bytes(), nil
}

// setPhoto replaces the photograph of a visitor. The old one is deleted.
func (s *Service) setPhoto(ctx context.Context, p *rbac.Principal, visitorID uuid.UUID, file []byte) error {
	// Before any work on the file.
	if err := s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		_, err := s.lock(ctx, q, p, visitorID)
		return err
	}); err != nil {
		return err
	}
	photo, err := redraw(file)
	if err != nil {
		return err
	}
	id, sum := uuid.New(), sha256.Sum256(photo)
	key := fmt.Sprintf("tenant/%s/visitor-photos/%s/%s", p.TenantID, visitorID, id)
	if err := s.Store.Put(ctx, key, jpegType, photo); err != nil {
		return err
	}
	return s.DB.InTenant(ctx, p.TenantID, func(q *db.Queries) error {
		if _, err := s.lock(ctx, q, p, visitorID); err != nil {
			return err
		}
		old, err := q.TakeCurrentPhoto(ctx, db.TakeCurrentPhotoParams{TenantID: p.TenantID, VisitorID: visitorID})
		if err != nil {
			return fmt.Errorf("remove old photo: %w", err)
		}
		if len(old) > 0 {
			if err := outbox.Add(ctx, q, s.Box, storage.Discard(p.TenantID, old...)); err != nil {
				return err
			}
		}
		if err := q.InsertVisitorPhoto(ctx, db.InsertVisitorPhotoParams{
			ID: id, TenantID: p.TenantID, VisitorID: visitorID, ObjectKey: key, ChecksumSha256: sum[:], CapturedBy: &p.UserID, FileSizeBytes: int64(len(photo)),
		}); err != nil {
			return fmt.Errorf("insert photo: %w", err)
		}
		return audit.Record(ctx, q, event(p, visitorID, "visitor.photo_changed", nil))
	})
}
