package main

import (
	"fmt"
	"io"
	"strings"
)

func checkSnapshotCommand(args []string, out, stderr io.Writer) int {
	compare := len(args) == 3 && args[1] == "--against-current" &&
		strings.TrimSpace(args[2]) != ""
	if (len(args) != 1 && !compare) || strings.TrimSpace(args[0]) == "" {
		fmt.Fprintln(stderr, "Uso: fila-atendimento --check-snapshot ARQUIVO [--against-current ATUAL]")
		return 2
	}
	backup, err := LoadSnapshotFile(args[0])
	if err != nil {
		fmt.Fprintln(stderr, "Nao foi possivel validar o snapshot.")
		return 1
	}
	if compare {
		current, err := LoadSnapshotFile(args[2])
		if err != nil {
			fmt.Fprintln(stderr, "Nao foi possivel validar o snapshot.")
			return 1
		}
		if backup.nextID < current.nextID {
			fmt.Fprintln(stderr, "O backup reduziria a sequencia de senhas.")
			return 1
		}
		fmt.Fprintln(out, "Snapshots validos; a sequencia nao retrocede.")
		return 0
	}
	fmt.Fprintln(out, "Snapshot valido.")
	return 0
}
