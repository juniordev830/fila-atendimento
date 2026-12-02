package main

import (
    "crypto/subtle"
    "errors"
    "net"
    "net/http"
    "strings"
    "unicode"
    "unicode/utf8"
)

// validateAPIToken rejects short, low-diversity and whitespace-containing credentials.
func validateAPIToken(token string) error {
    if token == "" {
        return nil
    }
    if !utf8.ValidString(token) || utf8.RuneCountInString(token) < 32 {
        return errors.New("API_TOKEN deve ter pelo menos 32 caracteres aleatorios")
    }
    unique := make(map[rune]struct{})
    for _, character := range token {
        if unicode.IsSpace(character) || unicode.IsControl(character) {
            return errors.New("API_TOKEN nao pode conter espacos ou caracteres de controle")
        }
        unique[character] = struct{}{}
    }
    if len(unique) < 12 {
        return errors.New("API_TOKEN deve conter pelo menos 12 caracteres distintos")
    }
    return nil
}

// validateBindAddress prevents accidental public exposure of unauthenticated
// state-changing endpoints. Token-authenticated deployments still require TLS.
func validateBindAddress(addr, token string) error {
    host, _, err := net.SplitHostPort(addr)
    if err != nil {
        return err
    }
    if token != "" || isLoopbackHost(host) {
        return nil
    }
    return errors.New("API_TOKEN obrigatorio para escutar fora de loopback")
}

func isLoopbackHost(host string) bool {
    return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}

func validateTLSConfig(addr, certFile, keyFile string) error {
    host, _, err := net.SplitHostPort(addr)
    if err != nil {
        return err
    }
    if (certFile == "") != (keyFile == "") {
        return errors.New("configure TLS_CERT_FILE e TLS_KEY_FILE juntos")
    }
    if certFile == "" && !isLoopbackHost(host) {
        return errors.New("TLS obrigatorio para escutar fora de loopback")
    }
    return nil
}

// secureHandler leaves only the health probe public when API_TOKEN is set.
// The bearer credential is never included in responses or logs.
func secureHandler(q *Queue, token string) http.Handler {
    inner := newHandler(q)
    if token == "" {
        return inner
    }
    expected := []byte("Bearer " + token)
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        if r.URL.Path == "/health" && r.Method == http.MethodGet {
            inner.ServeHTTP(w, r)
            return
        }
        w.Header().Set("Cache-Control", "no-store")
        values := r.Header.Values("Authorization")
        // Reject repeated credentials: intermediaries may interpret them differently.
        if len(values) != 1 || subtle.ConstantTimeCompare([]byte(values[0]), expected) != 1 {
            w.Header().Set("WWW-Authenticate", "Bearer")
            respond(w, http.StatusUnauthorized, map[string]string{"erro": "credencial obrigatoria"})
            return
        }
        inner.ServeHTTP(w, r)
    })
}
