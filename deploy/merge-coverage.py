#!/usr/bin/env python3
"""Merge Go coverage profiles without double-counting blocks.

`cat`-style merging duplicates every block that appears in more than one
profile (unit + integration runs of the same package), which understates
coverage. This merger keys blocks by (file, start, end, num_stmts) and sums
the hit counts, mirroring gocovmerge semantics.

Usage: merge-coverage.py OUT IN1 [IN2 ...]
"""
import sys


def parse_block(line):
    """`file:start,end num_stmts hit` -> (key, num_stmts, hits)."""
    parts = line.split()
    if len(parts) != 3:
        return None
    loc, num_stmts, hits = parts[0], int(parts[1]), int(parts[2])
    return (loc, num_stmts, hits)


def main():
    if len(sys.argv) < 3:
        print("usage: merge-coverage.py OUT IN1 [IN2 ...]", file=sys.stderr)
        return 1
    blocks = {}  # loc -> [num_stmts, hits]
    order = []   # keep the first-seen order for stable output
    duplicates = 0
    for path in sys.argv[2:]:
        with open(path, encoding="utf-8") as fh:
            for line in fh:
                line = line.strip()
                if not line or line.startswith("mode:"):
                    continue
                parsed = parse_block(line)
                if parsed is None:
                    continue
                loc, num_stmts, hits = parsed
                if loc in blocks:
                    if blocks[loc][0] != num_stmts:
                        print(f"conflicting block sizes for {loc}", file=sys.stderr)
                        return 1
                    blocks[loc][1] += hits
                    duplicates += 1
                else:
                    blocks[loc] = [num_stmts, hits]
                    order.append(loc)
    with open(sys.argv[1], "w", encoding="utf-8", newline="\n") as out:
        out.write("mode: set\n")
        for loc in order:
            num_stmts, hits = blocks[loc]
            out.write(f"{loc} {num_stmts} {hits}\n")
    print(
        f"merge: {len(order)} blocks "
        f"({duplicates} duplicate entries folded)",
        file=sys.stderr,
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
