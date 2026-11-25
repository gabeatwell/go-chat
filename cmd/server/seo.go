package main

import (
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// seoMarker is the placeholder inside web/index.html that the generated SEO
// <head> tags are injected into.
const seoMarker = "<!--SEO_HEAD-->"

// SEOConfig holds the site metadata used to build the <head> tags, robots.txt
// and sitemap.xml. Every field can be overridden with an environment variable
// so the same binary works across dev, staging and production domains.
type SEOConfig struct {
	SiteName      string
	Title         string
	Description   string
	Keywords      string
	Image         string // path relative to site root, e.g. /icons/icon-512.svg
	TwitterHandle string // optional, e.g. "@chatski"
}

// loadSEOConfig reads SEO settings from the environment, falling back to
// sensible defaults that match the manifest branding.
func loadSEOConfig() SEOConfig {
	return SEOConfig{
		SiteName:      envOr("SITE_NAME", "chatski"),
		Title:         envOr("SEO_TITLE", "chatski — Real-time chat built with Go"),
		Description:   envOr("SEO_DESCRIPTION", "A fast, installable real-time chat room built with Go and WebSockets. Join instantly — no signup required."),
		Keywords:      envOr("SEO_KEYWORDS", "chat, realtime chat, websocket chat, go chat, free chat room, group chat, chatski"),
		Image:         envOr("SEO_IMAGE", "/icons/icon-512.svg"),
		TwitterHandle: envOr("SEO_TWITTER", ""),
	}
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// baseURL derives an absolute origin (scheme://host) from the request so
// canonical URLs, Open Graph tags and the sitemap resolve correctly on any
// deployment domain, including behind a reverse proxy.
func baseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		scheme = proto
	}
	host := r.Host
	if fh := r.Header.Get("X-Forwarded-Host"); fh != "" {
		host = fh
	}
	return scheme + "://" + host
}

// headHTML renders the SEO block injected into the page <head>. The base
// argument must be an absolute origin (see baseURL).
func (c SEOConfig) headHTML(base string) string {
	pageURL := base + "/"
	imageURL := base + c.Image

	var b strings.Builder
	meta := func(attr, content string) {
		fmt.Fprintf(&b, "<meta %s content=%q>\n    ", attr, html.EscapeString(content))
	}
	og := func(prop, content string) {
		fmt.Fprintf(&b, "<meta property=%q content=%q>\n    ", "og:"+prop, html.EscapeString(content))
	}

	meta("name=\"description\"", c.Description)
	meta("name=\"keywords\"", c.Keywords)
	meta("name=\"robots\"", "index, follow, max-image-preview:large")
	fmt.Fprintf(&b, "<link rel=\"canonical\" href=%q>\n    ", html.EscapeString(pageURL))

	og("type", "website")
	og("site_name", c.SiteName)
	og("title", c.Title)
	og("description", c.Description)
	og("url", pageURL)
	og("image", imageURL)

	meta("name=\"twitter:card\"", "summary_large_image")
	meta("name=\"twitter:title\"", c.Title)
	meta("name=\"twitter:description\"", c.Description)
	meta("name=\"twitter:image\"", imageURL)
	if c.TwitterHandle != "" {
		meta("name=\"twitter:site\"", c.TwitterHandle)
	}

	// structured data (JSON-LD) for search engines.
	ld := map[string]any{
		"@context":      "https://schema.org",
		"@type":         "WebSite",
		"name":          c.SiteName,
		"description":   c.Description,
		"url":           pageURL,
		"inLanguage":    "en",
		"alternateName": c.Title,
	}
	if data, err := json.Marshal(ld); err == nil {
		fmt.Fprintf(&b, "<script type=\"application/ld+json\">%s</script>", data)
	}

	return strings.TrimRight(b.String(), "\n ")
}

// indexSEOHandler serves the SPA index page with the SEO block injected at the
// seoMarker, delegating every other path to a static file server over webDir.
// If index.html cannot be read it falls back to plain static serving.
func indexSEOHandler(cfg SEOConfig, webDir string) http.Handler {
	fs := http.FileServer(http.Dir(webDir))

	tpl, err := os.ReadFile(filepath.Join(webDir, "index.html"))
	if err != nil {
		log.Printf("seo: could not read index.html (%v); falling back to static file server", err)
		return fs
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p := r.URL.Path; p != "/" && p != "/index.html" {
			fs.ServeHTTP(w, r)
			return
		}
		out := strings.Replace(string(tpl), seoMarker, cfg.headHTML(baseURL(r)), 1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write([]byte(out))
	})
}

// robotsHandler serves a robots.txt that allows crawling of the public app and
// advertises the sitemap location.
func robotsHandler(cfg SEOConfig) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		base := baseURL(r)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprintf(w, "User-agent: *\nAllow: /\nDisallow: /admin\n\nSitemap: %s/sitemap.xml\n", base)
	}
}

// sitemapHandler serves a minimal sitemap for the single-page app.
func sitemapHandler(cfg SEOConfig) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		base := baseURL(r)
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		fmt.Fprintf(w, "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n"+
			"<urlset xmlns=\"http://www.sitemaps.org/schemas/sitemap/0.9\">\n"+
			"  <url>\n"+
			"    <loc>%s/</loc>\n"+
			"    <changefreq>daily</changefreq>\n"+
			"    <priority>1.0</priority>\n"+
			"  </url>\n"+
			"</urlset>\n", base)
	}
}
