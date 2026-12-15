// Package externalhands provides bounded, read-only external hands for
// GemBridge: safe workspace file inspection, public-network diagnosis and
// bounded public web reading. It never runs a shell, never sends
// credentials or cookies, and rejects private/local destinations
// (anti-SSRF) on the initial URL and on every redirect.
package externalhands

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxInspectBytes = 8 << 20 // 8 MiB hashed at most
	MaxWebBytes     = 512 << 10
	MaxTextRunes    = 8000
	Timeout         = 8 * time.Second
)

// Capabilities describes the hands and their hard limits.
func Capabilities() map[string]any {
	return map[string]any{
		"actions": []string{"capabilities", "inspect_file", "network_diagnose", "web_read"},
		"limits": map[string]any{
			"max_inspect_bytes": MaxInspectBytes, "max_web_bytes": MaxWebBytes,
			"max_text_runes": MaxTextRunes, "timeout_seconds": int(Timeout / time.Second),
			"shell": false, "cookies": false, "credentials_in_url": false,
			"private_destinations": false, "writes": false,
		},
		"note": "Read-only hands. Pure calculation stays in the local agent at 0 tokens; these hands are for server/workspace/network work only.",
	}
}

// InspectFile hashes and describes a file already resolved inside an
// authorized root by the caller. Symlinks are resolved and must stay
// inside root; directories and oversized files are declared, not read.
func InspectFile(root, resolved string) (map[string]any, error) {
	rootAbs, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("inspect root unavailable")
	}
	real, err := filepath.EvalSymlinks(resolved)
	if err != nil {
		return nil, fmt.Errorf("inspect target unavailable")
	}
	if real != rootAbs && !strings.HasPrefix(real, rootAbs+string(os.PathSeparator)) {
		return nil, fmt.Errorf("inspect target escapes authorized root")
	}
	info, err := os.Stat(real)
	if err != nil {
		return nil, err
	}
	rel, _ := filepath.Rel(rootAbs, real)
	out := map[string]any{"path": rel, "size_bytes": info.Size(),
		"modified_utc": info.ModTime().UTC().Format(time.RFC3339), "is_dir": info.IsDir()}
	if info.IsDir() {
		entries, err := os.ReadDir(real)
		if err != nil {
			return nil, err
		}
		names := []string{}
		for i, e := range entries {
			if i >= 100 {
				out["entries_truncated"] = true
				break
			}
			names = append(names, e.Name())
		}
		out["entries"] = names
		return out, nil
	}
	if info.Size() > MaxInspectBytes {
		out["sha256"] = nil
		out["note"] = "file exceeds inspect limit; hash not computed"
		return out, nil
	}
	f, err := os.Open(real)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, io.LimitReader(f, MaxInspectBytes+1)); err != nil {
		return nil, err
	}
	out["sha256"] = hex.EncodeToString(h.Sum(nil))
	return out, nil
}

func publicIP(ip netip.Addr) bool {
	return ip.IsValid() && !ip.IsLoopback() && !ip.IsPrivate() &&
		!ip.IsLinkLocalUnicast() && !ip.IsLinkLocalMulticast() &&
		!ip.IsMulticast() && !ip.IsUnspecified()
}

// ValidatePublicURL rejects non-http(s), credentials and literal
// private/local hosts. DNS results are checked again at dial time.
func ValidatePublicURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("invalid url")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("only http/https urls are allowed")
	}
	if u.User != nil {
		return nil, fmt.Errorf("credentials in url are not allowed")
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return nil, fmt.Errorf("private/local destination rejected")
	}
	if ip, err := netip.ParseAddr(host); err == nil && !publicIP(ip) {
		return nil, fmt.Errorf("private/local destination rejected")
	}
	return u, nil
}

// safeClient dials only IPs that resolve public, defeating DNS
// rebinding between validation and connection.
func safeClient() *http.Client {
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			var lastErr error
			d := &net.Dialer{Timeout: Timeout}
			for _, ipa := range ips {
				ip, ok := netip.AddrFromSlice(ipa.IP)
				if !ok || !publicIP(ip.Unmap()) {
					continue
				}
				conn, err := d.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
				if err == nil {
					return conn, nil
				}
				lastErr = err
			}
			if lastErr != nil {
				return nil, lastErr
			}
			return nil, fmt.Errorf("destination resolves to a private/local address")
		},
		TLSHandshakeTimeout: Timeout,
	}
	return &http.Client{Transport: transport, Timeout: Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("too many redirects")
			}
			_, err := ValidatePublicURL(req.URL.String())
			return err
		}}
}

var (
	tagRe   = regexp.MustCompile(`(?s)<[^>]+>`)
	spaceRe = regexp.MustCompile(`\s+`)
	titleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
)

// NetworkDiagnose reports DNS + HTTP status for a public URL without
// returning the body.
func NetworkDiagnose(raw string) (map[string]any, error) {
	u, err := ValidatePublicURL(raw)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, u.Hostname())
	if err != nil {
		return nil, fmt.Errorf("dns lookup failed: %v", err)
	}
	addrs := []string{}
	for _, ipa := range ips {
		ip, ok := netip.AddrFromSlice(ipa.IP)
		if !ok || !publicIP(ip.Unmap()) {
			return nil, fmt.Errorf("destination resolves to a private/local address")
		}
		addrs = append(addrs, ip.Unmap().String())
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodHead, u.String(), nil)
	req.Header.Set("User-Agent", "gembridge-companion-go/external-hands")
	start := time.Now()
	resp, err := safeClient().Do(req)
	if err != nil {
		return map[string]any{"url": u.String(), "dns": addrs, "reachable": false,
			"error": err.Error()}, nil
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return map[string]any{"url": u.String(), "dns": addrs, "reachable": true,
		"status": resp.StatusCode, "final_url": resp.Request.URL.String(),
		"latency_ms": time.Since(start).Milliseconds()}, nil
}

// WebRead fetches a bounded public page and returns title + plain text.
func WebRead(raw string) (map[string]any, error) {
	u, err := ValidatePublicURL(raw)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), Timeout)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	req.Header.Set("User-Agent", "gembridge-companion-go/external-hands")
	req.Header.Set("Accept", "text/html,text/plain;q=0.9")
	resp, err := safeClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxWebBytes+1))
	if err != nil {
		return nil, err
	}
	truncated := len(body) > MaxWebBytes
	if truncated {
		body = body[:MaxWebBytes]
	}
	text := string(body)
	title := ""
	if m := titleRe.FindStringSubmatch(text); m != nil {
		title = strings.TrimSpace(html.UnescapeString(spaceRe.ReplaceAllString(tagRe.ReplaceAllString(m[1], " "), " ")))
	}
	plain := strings.TrimSpace(spaceRe.ReplaceAllString(html.UnescapeString(tagRe.ReplaceAllString(text, " ")), " "))
	if utf8.RuneCountInString(plain) > MaxTextRunes {
		plain = string([]rune(plain)[:MaxTextRunes])
		truncated = true
	}
	return map[string]any{"url": u.String(), "final_url": resp.Request.URL.String(),
		"status": resp.StatusCode, "title": title, "text": plain,
		"bytes_read": len(body), "truncated": truncated,
		"note": "Public page text only; no cookies, no JavaScript, login walls are not bypassed."}, nil
}
