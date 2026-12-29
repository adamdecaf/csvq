// Licensed to Adam Shannon under one or more contributor
// license agreements. See the NOTICE file distributed with
// this work for additional information regarding copyright
// ownership. The Moov Authors licenses this file to you under
// the Apache License, Version 2.0 (the "License"); you may
// not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing,
// software distributed under the License is distributed on an
// "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied.  See the License for the
// specific language governing permissions and limitations
// under the License.

package cli

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// SortKey is one output sort column. Desc is true for -sort.dsc.
type SortKey struct {
	Name string
	Desc bool
}

type FileOpts struct {
	Delimiter   rune
	ShowHeaders bool

	KeepCols    []string
	KeepIndices []string
	DropIndices []string
	SortKeys    []SortKey
}

type File struct {
	Headers []string
	Lines   []Line
	Opts    FileOpts
}

type Line []string

func HandleFile(opts FileOpts, r io.Reader) (*File, error) {
	if r == nil {
		return nil, errors.New("missing file")
	}

	rdr := csv.NewReader(r)
	rdr.Comma = opts.Delimiter

	headers, err := rdr.Read()
	if err != nil {
		if err == io.EOF {
			return nil, nil
		}
		return nil, err
	}

	var headerIndexes map[int]int
	var output File
	if len(opts.KeepIndices) > 0 || len(opts.DropIndices) > 0 {
		indices, err := selectIndices(opts, len(headers))
		if err != nil {
			return nil, err
		}
		headerIndexes = make(map[int]int, len(indices))
		for dst, src := range indices {
			headerIndexes[src] = dst
			output.Headers = append(output.Headers, headers[src])
		}
		opts.KeepCols = output.Headers
	} else {
		if len(opts.KeepCols) == 0 {
			opts.KeepCols = headers
		}
		headerIndexes = make(map[int]int)
		for src, header := range headers {
			for dst, name := range opts.KeepCols {
				if strings.EqualFold(strings.TrimSpace(header), strings.TrimSpace(name)) {
					headerIndexes[src] = dst
					output.Headers = append(output.Headers, name)
				}
			}
		}
	}
	output.Opts = opts
	toKeep := opts.KeepCols

	lineNumber := 1
	for {
		lineNumber += 1

		cols, err := rdr.Read()
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, fmt.Errorf("line %d failed to parse: %v", lineNumber, err)
		}

		line := make(Line, len(toKeep))
		for i := range cols {
			if keepIdx, exists := headerIndexes[i]; exists {
				line[keepIdx] = cols[i] // format output according to -keep order
			}
		}

		output.Lines = append(output.Lines, line)
	}

	if len(opts.SortKeys) > 0 {
		// Row values are stored in -keep order, which can differ from output.Headers.
		resolved, err := resolveSortKeys(toKeep, opts.SortKeys)
		if err != nil {
			return nil, err
		}
		sort.SliceStable(output.Lines, func(i, j int) bool {
			for _, key := range resolved {
				cmp := compareCell(output.Lines[i][key.idx], output.Lines[j][key.idx])
				if cmp == 0 {
					continue
				}
				if key.desc {
					return cmp > 0
				}
				return cmp < 0
			}
			return false
		})
	}
	return &output, nil
}

// selectIndices converts one-based CLI positions to input offsets in output order.
func selectIndices(opts FileOpts, width int) ([]int, error) {
	if len(opts.KeepCols) > 0 || (len(opts.KeepIndices) > 0 && len(opts.DropIndices) > 0) {
		return nil, errors.New("use only one of -keep, -i and -I")
	}
	values := opts.KeepIndices
	drop := len(opts.DropIndices) > 0
	if drop {
		values = opts.DropIndices
	}
	seen := make(map[int]bool)
	var indices []int
	for _, value := range values {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > width {
			return nil, fmt.Errorf("invalid column index %q (expected 1 to %d)", value, width)
		}
		if seen[n-1] {
			return nil, fmt.Errorf("duplicate column index %d", n)
		}
		seen[n-1] = true
		if !drop {
			indices = append(indices, n-1)
		}
	}
	if drop {
		for i := 0; i < width; i++ {
			if !seen[i] {
				indices = append(indices, i)
			}
		}
		if len(indices) == 0 {
			return nil, errors.New("cannot drop all columns")
		}
	}
	return indices, nil
}

type resolvedSortKey struct {
	idx  int
	desc bool
}

func resolveSortKeys(cols []string, keys []SortKey) ([]resolvedSortKey, error) {
	var out []resolvedSortKey
	for _, key := range keys {
		name := strings.TrimSpace(key.Name)
		if name == "" {
			continue
		}
		idx := indexCol(cols, name)
		if idx < 0 {
			return nil, fmt.Errorf("unknown sort column %q", key.Name)
		}
		out = append(out, resolvedSortKey{idx: idx, desc: key.Desc})
	}
	return out, nil
}

func indexCol(cols []string, name string) int {
	for i, col := range cols {
		if strings.EqualFold(strings.TrimSpace(col), name) {
			return i
		}
	}
	return -1
}

// compareCell orders numeric-looking cells as numbers, otherwise as strings.
func compareCell(a, b string) int {
	an, aErr := strconv.ParseFloat(strings.TrimSpace(a), 64)
	bn, bErr := strconv.ParseFloat(strings.TrimSpace(b), 64)
	if aErr == nil && bErr == nil {
		switch {
		case an < bn:
			return -1
		case an > bn:
			return 1
		default:
			return 0
		}
	}
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}
