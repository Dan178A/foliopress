// Comando servidor de FolioPress: API HTTP para guardar documentos, subir
// imágenes y compilar PDF/DOCX con Typst.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Dan178A/foliopress/server/internal/api"
	"github.com/Dan178A/foliopress/server/internal/assets"
	"github.com/Dan178A/foliopress/server/internal/compiler"
)

func main() {
	port := env("PORT", "8081")
	dataDir := env("DATA_DIR", "data")

	maxUpload := int64(0)
	if v := os.Getenv("MAX_UPLOAD_BYTES"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			log.Fatalf("MAX_UPLOAD_BYTES inválido: %q", v)
		}
		maxUpload = n
	}

	store, err := assets.NewStore(filepath.Join(dataDir, "assets"), maxUpload)
	if err != nil {
		log.Fatalf("no se pudo inicializar el almacén de activos: %v", err)
	}

	comp, err := compiler.New(store, compiler.Options{TypstBin: os.Getenv("TYPST_BIN")})
	if err != nil {
		log.Fatalf("no se pudo inicializar el compilador: %v", err)
	}
	if !comp.Available() {
		log.Printf("aviso: %v", compiler.ErrTypstNotFound)
		log.Printf("la vista previa responderá 503 hasta que se configure TYPST_BIN")
	} else {
		log.Printf("Typst: %s", comp.TypstPath())
	}

	origins := splitList(env("CORS_ORIGIN", "http://localhost:3104,http://127.0.0.1:3104"))
	srv := api.New(comp, store, api.Options{CORSOrigins: origins})

	httpServer := &http.Server{
		Addr:              ":" + port,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("FolioPress escuchando en http://localhost:%s", port)
		errCh <- httpServer.ListenAndServe()
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-errCh:
		if err != nil && err != http.ErrServerClosed {
			log.Fatalf("el servidor se detuvo: %v", err)
		}
	case sig := <-stop:
		log.Printf("recibida señal %v; cerrando…", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(ctx); err != nil {
			log.Printf("cierre forzado: %v", err)
		}
	}
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func splitList(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
