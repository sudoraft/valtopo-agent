// Package logbuf keeps the agent log's last lines in memory; the local UI's Logs page reads them from here.
package logbuf

import (
	"io"
	"strings"
	"sync"
)

// Buffer is a concurrency-safe ring of the last N lines. Everything written is also passed to an underlying writer.
type Buffer struct {
	mu      sync.Mutex
	lines   []string
	next    int
	full    bool
	partial strings.Builder
	out     io.Writer
}

// maxLineBytes caps one stored line; the rest of a longer line is dropped (the underlying writer still gets all of
// it). Without it a single line without an end, or a very long one, would grow the buffer without bound.
const maxLineBytes = 8 << 10

// New creates a buffer that keeps at most size lines (at least one).
func New(size int, out io.Writer) *Buffer {
	size = max(size, 1)
	return &Buffer{lines: make([]string, size), out: out}
}

// Write splits the bytes into lines and stores them (io.Writer).
func (b *Buffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, r := range string(p) {
		if r == '\n' {
			b.lines[b.next] = b.partial.String()
			b.partial.Reset()
			b.next = (b.next + 1) % len(b.lines)
			if b.next == 0 {
				b.full = true
			}
			continue
		}
		if b.partial.Len() < maxLineBytes {
			b.partial.WriteRune(r)
		}
	}
	if b.out != nil {
		return b.out.Write(p)
	}
	return len(p), nil
}

// Lines returns the stored lines from newest to oldest.
func (b *Buffer) Lines() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	count := b.next
	if b.full {
		count = len(b.lines)
	}
	result := make([]string, 0, count)
	for i := 1; i <= count; i++ {
		result = append(result, b.lines[(b.next-i+len(b.lines))%len(b.lines)])
	}
	return result
}
