package main

import (
	"log"

	"github.com/zc310/ofd-pdf-converter/internal/ui"
)

func main() {
	if err := ui.Run(); err != nil {
		log.Fatal(err)
	}
}
