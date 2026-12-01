package socialmcp

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// imageLimit is the largest file sent straight to POST /media; anything bigger uses an upload link.
const imageLimit = 5 * 1024 * 1024

// partTimeout is the default timeout for each video part (up to 16 MB) and for completing the
// upload: slow uplinks need minutes.
const partTimeout = 10 * time.Minute

// timeoutGiven reports whether opts set a timeout.
func timeoutGiven(opts []Option) bool {
	var cfg config
	for _, o := range opts {
		o(&cfg)
	}
	return cfg.timeoutSet
}

var contentTypes = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
	".gif":  "image/gif",
	".mp4":  "video/mp4",
	".m4v":  "video/mp4",
	".mov":  "video/quicktime",
}

// MediaService adds images and videos for posts.
type MediaService struct{ c *Client }

// Create adds an image or video from a public https link (Dropbox and Google Drive share links work too).
func (s *MediaService) Create(ctx context.Context, params MediaCreateParams, opts ...Option) (*Media, error) {
	return call[Media](ctx, s.c, request{method: http.MethodPost, path: "/media", body: params}, opts)
}

// UploadFile uploads the image or video at path. See Upload.
func (s *MediaService) UploadFile(ctx context.Context, path string, params UploadParams, opts ...Option) (*Media, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, newError(err, "opening the file")
	}
	defer f.Close()
	return s.Upload(ctx, f, params, opts...)
}

// Upload uploads an image (JPG, PNG, WebP, GIF up to 5 MB) or a video (MP4 or MOV up to 1 GB) and
// returns its media, whose ID goes in a Part's MediaIDs. Videos, and any file over 5 MB, are sent in
// parts read straight from r, so large files never sit in memory.
//
// r is usually an *os.File or a *bytes.Reader. Its size comes from its Size or Stat method, or
// from params.Size. Images and videos are told apart by params.ContentType, or else by the file
// name's extension (.mp4, .m4v and .mov are videos).
//
//	video, err := client.Media.UploadFile(ctx, "demo.mp4", socialmcp.UploadParams{Alt: "A 30-second demo"})
func (s *MediaService) Upload(ctx context.Context, r io.ReaderAt, params UploadParams, opts ...Option) (*Media, error) {
	size := params.Size
	if size == 0 {
		switch v := r.(type) {
		case interface{ Size() int64 }:
			size = v.Size()
		case interface{ Stat() (os.FileInfo, error) }:
			fi, err := v.Stat()
			if err != nil {
				return nil, newError(err, "reading the file's size")
			}
			size = fi.Size()
		default:
			return nil, newError(nil, "can't tell the file's size: set UploadParams.Size")
		}
	}
	name := params.Filename
	if name == "" {
		if n, ok := r.(interface{ Name() string }); ok {
			name = filepath.Base(n.Name())
		} else {
			name = "file"
		}
	}
	if size == 0 {
		return nil, newError(nil, "%s is empty (0 bytes): there is nothing to upload", name)
	}
	// An explicit video/… type means a video. No type, or a generic one, falls back to the extension.
	ctype := strings.ToLower(strings.TrimSpace(strings.SplitN(params.ContentType, ";", 2)[0]))
	if ctype == "" || ctype == "application/octet-stream" || ctype == "binary/octet-stream" {
		ctype = contentTypes[strings.ToLower(filepath.Ext(name))]
	}

	if !strings.HasPrefix(ctype, "video/") && size <= imageLimit {
		form, formType, err := multipartBody(io.NewSectionReader(r, 0, size), name, ctype, params.Alt)
		if err != nil {
			return nil, err
		}
		req := request{method: http.MethodPost, path: "/media", form: form, formContentType: formType}
		return call[Media](ctx, s.c, req, opts)
	}

	up, err := s.c.Uploads.Create(ctx, UploadCreateParams{Size: size, Alt: params.Alt}, opts...)
	if err != nil {
		return nil, err
	}
	// Check the link fits the file before sending anything: every part PartSize bytes, the last one
	// smaller.
	if up.Size != size || up.PartSize <= 0 || int64(up.Parts) != (size+up.PartSize-1)/up.PartSize {
		return nil, newError(nil, "unexpected answer from the API: the upload link wants %d parts of %d bytes for %d bytes, but the file is %d bytes", up.Parts, up.PartSize, up.Size, size)
	}
	// Sending a part takes as long as the connection needs: unless a timeout was given for this
	// upload, each part (and complete, which puts the video together) gets 10 minutes, or the
	// client's timeout if that's longer.
	partOpts := opts
	if !timeoutGiven(opts) && s.c.cfg.timeout > 0 && s.c.cfg.timeout < partTimeout {
		partOpts = append(append([]Option(nil), opts...), WithTimeout(partTimeout))
	}
	for n := 1; n <= up.Parts; n++ {
		start := int64(n-1) * up.PartSize
		length := min(up.PartSize, size-start)
		req := request{
			method: http.MethodPut,
			url:    up.UploadURL + "/parts/" + strconv.Itoa(n),
			raw:    func() io.Reader { return io.NewSectionReader(r, start, length) },
			rawLen: length,
		}
		if err := s.c.do(ctx, req, nil, partOpts); err != nil {
			return nil, err
		}
	}
	return call[Media](ctx, s.c, request{method: http.MethodPost, url: up.UploadURL + "/complete"}, partOpts)
}

func multipartBody(file io.Reader, name, ctype, alt string) ([]byte, string, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, name))
	h.Set("Content-Type", ctype)
	part, err := w.CreatePart(h)
	if err != nil {
		return nil, "", err
	}
	if _, err := io.Copy(part, file); err != nil {
		return nil, "", newError(err, "reading the file")
	}
	if alt != "" {
		if err := w.WriteField("alt", alt); err != nil {
			return nil, "", err
		}
	}
	if err := w.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), w.FormDataContentType(), nil
}
