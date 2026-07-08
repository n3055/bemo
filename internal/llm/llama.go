package llm

import (
	"bytes"
	"context"
	"os/exec"
)

type Llama struct {
	Binary string
	Model  string
}

func New(binary, model string) *Llama {
	return &Llama{
		Binary: binary,
		Model:  model,
	}
}

func (l *Llama) Generate(ctx context.Context, prompt string) (string, error) {

	cmd := exec.CommandContext(
		ctx,
		l.Binary,
		"-m", l.Model,
		"-p", prompt,
		"-n", "256",
	)

	var out bytes.Buffer
	var err bytes.Buffer

	cmd.Stdout = &out
	cmd.Stderr = &err

	if e := cmd.Run(); e != nil {
		return "", e
	}

	return out.String(), nil
}
