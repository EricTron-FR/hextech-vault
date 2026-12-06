// Package images downloads card images once and serves them from disk afterwards.
package images

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	userAgent  = "riftbound-collection (usage privé)"
	workers    = 2
	thumbWidth = "256"
	riotCDN    = "cmsassets.rgpub.io" // Riot's image CDN converts and resizes on request
)

// Downloader fetches full images and, where the host resizes on demand, thumbnails.
type Downloader struct {
	HTTP *http.Client
	// Variants turns the address a source gives into the addresses to download:
	// the full image, a thumbnail ("" when the host offers none) and the file
	// extension of the full image ("" to keep the one of the address).
	Variants func(imageURL string) (full, thumb, ext string)
}

func New() *Downloader {
	return &Downloader{HTTP: &http.Client{Timeout: 60 * time.Second}, Variants: Variants}
}

// Variants asks Riot's CDN for WebP (a tenth of the PNG's size) and a 256 px
// thumbnail. Any other host is downloaded as is, without a thumbnail.
func Variants(imageURL string) (full, thumb, ext string) {
	u, err := url.Parse(imageURL)
	// OpenRift serves fixed sizes side by side: <id>-full.webp and <id>-240w.webp.
	if err == nil && u.Host == "openrift.app" && strings.HasSuffix(u.Path, "-full.webp") {
		return imageURL, strings.TrimSuffix(imageURL, "-full.webp") + "-240w.webp", ".webp"
	}
	if err != nil || u.Host != riotCDN {
		return imageURL, "", ""
	}
	sep := "?"
	if u.RawQuery != "" {
		sep = "&"
	}
	full = imageURL + sep + "fm=webp"
	return full, full + "&w=" + thumbWidth, ".webp"
}

type job struct {
	key, name   string
	full, thumb string // addresses to download; thumb is "" when there is none
}

// Download fetches the image of every card in urls (card key -> URL) that is
// not on disk yet, and records its path, relative to dataDir, in card.image_path.
// A failed download is counted, not fatal: the next run tries again.
func (d *Downloader) Download(ctx context.Context, db *sql.DB, dataDir string, urls map[string]string) (downloaded, failed int, err error) {
	known := map[string]string{}
	rows, err := db.QueryContext(ctx, `SELECT riftbound_id, COALESCE(image_path, '') FROM card`)
	if err != nil {
		return 0, 0, err
	}
	for rows.Next() {
		var key, p string
		if err := rows.Scan(&key, &p); err != nil {
			rows.Close()
			return 0, 0, err
		}
		known[key] = p
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}

	dir := filepath.Join(dataDir, "images")
	if err := os.MkdirAll(filepath.Join(dir, "thumb"), 0o755); err != nil {
		return 0, 0, err
	}

	var jobs []job
	for key, raw := range urls {
		current, inDB := known[key]
		if !inDB || raw == "" {
			continue
		}
		variants := d.Variants
		if variants == nil {
			variants = Variants
		}
		full, thumb, ext := variants(raw)
		j := job{key: key, name: fileName(key, raw, ext), full: full, thumb: thumb}
		if current != "" && exists(filepath.Join(dataDir, current)) && (j.thumb == "" || exists(thumbPath(dir, j.name))) {
			continue
		}
		jobs = append(jobs, j)
	}

	type result struct {
		job job
		err error
	}
	in := make(chan job)
	out := make(chan result)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range in {
				out <- result{j, d.fetch(ctx, dir, j)}
			}
		}()
	}
	go func() {
		for _, j := range jobs {
			in <- j
		}
		close(in)
		wg.Wait()
		close(out)
	}()

	var dbErr error
	for r := range out {
		if r.err != nil {
			failed++
			continue
		}
		if _, e := db.ExecContext(ctx, `UPDATE card SET image_path = ? WHERE riftbound_id = ?`,
			path.Join("images", r.job.name), r.job.key); e != nil && dbErr == nil {
			dbErr = e
		}
		downloaded++
	}
	return downloaded, failed, dbErr
}

func (d *Downloader) fetch(ctx context.Context, dir string, j job) error {
	if err := d.save(ctx, j.full, filepath.Join(dir, j.name)); err != nil {
		return err
	}
	if j.thumb == "" {
		return nil
	}
	return d.save(ctx, j.thumb, thumbPath(dir, j.name))
}

// save downloads to a temporary file and renames it, so a partial file is never left behind.
func (d *Downloader) save(ctx context.Context, rawURL, dst string) error {
	httpc := d.HTTP
	if httpc == nil {
		httpc = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := httpc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %d", rawURL, resp.StatusCode)
	}
	tmp := dst + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, io.LimitReader(resp.Body, 32<<20))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// fileName is the card key made filesystem-safe, with the extension of the URL path.
func fileName(key, rawURL, forcedExt string) string {
	ext := ".png"
	if forcedExt != "" {
		ext = forcedExt
	} else if u, err := url.Parse(rawURL); err == nil {
		if e := strings.ToLower(path.Ext(u.Path)); len(e) >= 2 && len(e) <= 5 {
			ext = e
		}
	}
	safe := strings.Map(func(r rune) rune {
		switch {
		case r == '*':
			return 's'
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			return r
		}
		return '_'
	}, strings.ToLower(key))
	return safe + ext
}

func thumbPath(dir, name string) string {
	return filepath.Join(dir, "thumb", strings.TrimSuffix(name, filepath.Ext(name))+".webp")
}

func exists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir() && st.Size() > 0
}
