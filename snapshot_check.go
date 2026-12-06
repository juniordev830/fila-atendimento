package main

import (
	"fmt"
	"io"
	"strings"
)

func checkSnapshotCommand(args []string, out, stderr io.Writer) int {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		fmt.Fprintln(stderr, "Uso: fila-atendimento --check-snapshot ARQUIVO")
		return 2
	}
	if _, err := LoadSnapshotFile(args[0]); err != nil {
		fmt.Fprintln(stderr, "Nao foi possivel validar o snapshot.")
		return 1
	}
	fmt.Fprintln(out, "Snapshot valido.")
	return 0
}
