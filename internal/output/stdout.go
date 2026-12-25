package output

import "os"

type Stdout struct{}

func (Stdout) Write(p []byte) (int, error) { return os.Stdout.Write(p) }
