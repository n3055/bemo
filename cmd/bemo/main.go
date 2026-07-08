package main

import (
	"context"
	"fmt"

	"github.com/neoss/bemo/internal/llm"
)

func main() {

	model := llm.New(
		"third_party/llama.cpp/build/bin/llama-cli",
		"models/llm/Qwen3-4B-Q4_K_M.gguf",
	)

	reply, err := model.Generate(
		context.Background(),
		"Who are you?",
	)

	if err != nil {
		panic(err)
	}

	fmt.Println(reply)
}
