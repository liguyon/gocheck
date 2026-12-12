package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

const diagnosticLineBytes = 4096

type diagnosticReport struct {
	lines     []string
	limit     int
	truncated bool
}

func (r *diagnosticReport) add(line string) {
	if r.limit == 0 || r.truncated {
		return
	}
	line = strings.TrimRight(line, " \t\r")
	if strings.TrimSpace(line) == "" {
		return
	}
	if len(r.lines) == r.limit {
		r.truncated = true
		return
	}
	if len(line) > diagnosticLineBytes {
		end := diagnosticLineBytes
		for end > 0 && !utf8.RuneStart(line[end]) {
			end--
		}
		line = line[:end] + " …"
	}
	r.lines = append(r.lines, line)
}

func (r *diagnosticReport) read(log io.ReadSeeker) error {
	if r.limit == 0 || r.truncated {
		return nil
	}
	return readLines(log, diagnosticLineBytes, func(line []byte, clipped bool) bool {
		text := string(line)
		if clipped {
			text += " …"
		}
		r.add(text)
		return !r.truncated
	})
}

func (r *diagnosticReport) print(w io.Writer) error {
	for _, line := range r.lines {
		if _, err := fmt.Fprintln(w, line); err != nil {
			return err
		}
	}
	if r.truncated {
		_, err := fmt.Fprintln(w, "... diagnostics truncated")
		return err
	}
	return nil
}

// readLines keeps only the prefix of a long record and consumes the rest before
// advancing. The callback may stop reading once its report is full.
func readLines(log io.ReadSeeker, size int, visit func(line []byte, clipped bool) bool) error {
	if _, err := log.Seek(0, io.SeekStart); err != nil {
		return err
	}
	reader := bufio.NewReaderSize(log, size)
	for {
		line, more, err := reader.ReadLine()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if !visit(line, more) {
			return nil
		}
		for more {
			_, more, err = reader.ReadLine()
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return err
			}
		}
	}
}
