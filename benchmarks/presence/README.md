# Presence tracking for optional fields

Lens chose [ordinary scalar fields with private presence metadata](../../DESIGN.md#omission-before-transformation). This benchmark compares two ways to store that metadata. Both preserve the same Go fields, JSON keys and structured log attributes.

The [fixture generator](run.go) emits six concrete Go types. Each has a required `int64` ID and 16, 64 or 128 named optional `int64` fields. The source fields are durations. The projectors apply the equivalent of `lens:"format=ms,omitempty"`. A zero duration omits the field, while 500 µs emits an integer zero.

| Optional fields | Individual booleans | Packed bits | Boolean view | Packed view | Bytes saved per view |
|---:|---|---|---:|---:|---:|
| 16 | 16 × `bool` | `uint64` | 152 B | 144 B | 8 B |
| 64 | 64 × `bool` | `uint64` | 584 B | 528 B | 56 B |
| 128 | 128 × `bool` | `[2]uint64` | 1,160 B | 1,048 B | 112 B |

These are measured inline sizes on amd64, including the ID and all values. Both layouts put the metadata together after the scalar fields. Actual sizes depend on field types, ordering and padding. No slice or heap-allocated bitset is involved.

The fixtures predate the [nil-root decision](../../DESIGN.md#nil-roots) and measure field presence alone. In a root view, 16 optional fields leave a spare bit for the nil marker. At 64 and 128 fields the additional boolean and any alignment padding are outside these measurements.

**[Decision for v1](../../DESIGN.md#presence-bitsets).** Pack the flags and [build each word in a local variable](#writing-each-packed-word-once). This saved 8–112 bytes per view in these fixtures and kept projection costs close to individual flags. Individual flags are simpler to inspect and generally cheaper to scan.

## What the code measures

For field 65, the boolean variant writes `v.hasF65 = true`. The direct bitset variant writes `v.presence[1] |= 1 << 0`. The chosen `-local` variant writes `bits1 |= 1 << 0` and later assigns `v.presence[1] = bits1` once. The generator computes the word and bit at generation time. The same constant positions are used when reading the fields.

The [test harness](testdata/harness_test.go) checks each field in isolation, including the boundary between fields 64 and 65. For each layout it also checks four sets of 32 records. The expected keys and values come directly from the source records. Each case checks JSON, the event in a real `slog.JSONHandler`, and the checksum of all the presence checks.

| Stage | Timed work |
|---|---|
| `Project` | Read a source record and construct a typed view. |
| `Scan` | On a prebuilt view, call every named presence accessor and add the indices of present fields. This measures a full scan. |
| `ProjectJSON` | Construct the view and call `json.Marshal`. Both variants append the same fixed ASCII keys and integer values. |
| `ProjectSlog` | Construct the view and log one grouped attribute with an enabled JSON handler writing to `io.Discard`. |

Each timed loop rotates through 32 records. Empty, sparse, half and full inputs have 0%, 12.5%, 50% and 100% of their optional fields present. A fixed seed varies the positions across records while keeping the inputs identical for both layouts. The output stages use matching buffer capacities and attribute builders. The serializers are specialized for these numeric fixtures, so their absolute timings are specific to this experiment.

## Results

The test machine ran Go 1.27.3 on darwin/amd64, Intel Core i5-1038NG7. All six types passed the same omission, JSON and structured logging checks.

### Space and allocations

Both layouts used **zero heap allocations** for projection and scanning at every size and density. Projection plus JSON used four allocations and projection plus `slog` used two. Packing the flags reduced the number of bytes allocated. The table shows the difference between the two layouts' median allocated bytes per operation with all fields present.

| Optional fields | Inline bytes saved | Heap bytes saved per JSON operation | Heap bytes saved per log operation |
|---:|---:|---:|---:|
| 16 | 8 | 32 | 16 |
| 64 | 56 | 128 | 64 |
| 128 | 112 | 256 | 128 |

### CPU time for projection and presence checks

Wall times varied substantially, so a [separate probe](testdata/cpu_test.go) also measured process CPU time for the two allocation-free stages. It sums user and system time from `getrusage` with `GOMAXPROCS=1`. After a warm-up, each pair visits 2²¹ optional fields per layout, alternating which layout goes first. This reduces the influence of time waiting for the CPU. The measurement still includes Go runtime work.

Each cell below shows the median **CPU nanoseconds per view** for **individual flags / packed bits** from [ten pairs per condition](cpu.csv). The packed projector updates the word in the view for every present field.

| Optional fields | Empty | 12.5% present | 50% present | 100% present |
|---:|---:|---:|---:|---:|
| 16 | 24.9 / 24.2 | 25.7 / 26.5 | 32.7 / 34.9 | 45.2 / 55.1 |
| 64 | 113.5 / 100.9 | 118.0 / 117.6 | 133.7 / 158.9 | 188.2 / 266.3 |
| 128 | 215.3 / 218.5 | 242.3 / 245.1 | 327.9 / 364.8 | 367.0 / 505.5 |

The cost of projecting sparse records was close. With every field present, individual flags took less CPU time in all 30 pairs. For a full scan of a prebuilt view, the median paired ratio of packed time to boolean time across all four densities was 1.13× at 16 fields, 1.08× at 64 and 1.02× at 128.

### Writing each packed word once

The `-local` variant builds the same bitset in one or two local `uint64` variables. It assigns each word to the view once, after projecting the fields. This changes only the projector. The view size, accessors and serializers are identical to the first bitset version.

The [second CPU run](cpu-local.csv) repeated the boolean baseline. Compare the two numbers **within each cell**, since the machine's performance varied between runs. Units are median CPU ns per projection for **individual flags / locally accumulated bits**.

| Optional fields | Empty | 12.5% present | 50% present | 100% present |
|---:|---:|---:|---:|---:|
| 16 | 23.8 / 25.7 | 25.3 / 26.8 | 30.4 / 31.0 | 42.1 / 42.5 |
| 64 | 93.3 / 93.1 | 100.0 / 100.0 | 131.4 / 116.9 | 174.1 / 163.1 |
| 128 | 212.7 / 189.7 | 233.5 / 224.6 | 315.9 / 331.3 | 350.5 / 355.7 |

With every field present the median paired time ratios fell from 1.20×, 1.41× and 1.41× with direct writes to 1.00×, 0.92× and 1.05× with local variables. Both layouts still used zero heap allocations for the full-input projection. The local variant addresses the cost of setting bits. Reading a bit still requires a mask.

### CPU time including serialization

The [output probe](cpu-output.csv) compared flags with the local variant using 2¹⁶ optional fields per sample. The table combines those results with the projection and scan measurements from the [local variant](cpu-local.csv). Each entry is the median of 40 paired CPU time ratios across the four densities. Below 1 means packed bits used less CPU time.

| Optional fields | Project | Scan | Project + JSON | Project + slog |
|---:|---:|---:|---:|---:|
| 16 | 1.05× | 1.14× | 0.98× | 0.95× |
| 64 | 0.93× | 1.10× | 0.97× | 0.98× |
| 128 | 0.97× | 1.05× | 1.01× | 0.97× |

Packed bits used less CPU time in 63 of 120 JSON pairs and 71 of 120 logging pairs. Results varied with occupancy. For example, with 64 fields the median logging ratio was 0.93× at 12.5% occupancy and 1.05× at full occupancy. These results support the space savings without establishing a consistent speed advantage.

### Wall time including serialization

The [Go benchmark data](results.csv) contains 768 timings comparing flags with **direct writes** to packed words, from eight rounds of 96 cases with `-cpu=1` and `-benchtime=100ms`. Each cell below is the median of 32 paired ratios, one per density and round. A ratio below 1 means packed bits took less time. The order of the layouts alternated each round.

| Optional fields | Project | Scan | Project + JSON | Project + slog |
|---:|---:|---:|---:|---:|
| 16 | 1.27× | 1.11× | 1.27× | 0.89× |
| 64 | 0.96× | 1.17× | 0.79× | 1.17× |
| 128 | 0.98× | 0.97× | 0.88× | 0.98× |

Individual JSON ratios ranged from 0.04× to 31.26×. Packed bits won 50 of the 96 logging pairs. The wall times are too noisy to recommend a layout on the basis of end-to-end logging speed.

## Reproduce

From the Lens project root, run the correctness checks for individual flags and the chosen bitset implementation and print the view sizes.

```sh
go run ./benchmarks/presence/run.go -local -v
```

For a quick comparison, run one round.

```sh
go run ./benchmarks/presence/run.go -local -run '^$' -bench '^BenchmarkPresence' -benchmem -benchtime=100ms -cpu=1
```

To reproduce the original wall times for direct bitset updates, omit `-local`. Compile the fixtures once and alternate which layout runs first within each pair. The `-source` option also lets you inspect the generated code. The following commands leave the generated test file, binary and results in a temporary directory.

```sh
work=$(mktemp -d)
go run ./benchmarks/presence/run.go -source > "$work/fixtures_test.go"
go test -c -o "$work/suite.test" "$work/fixtures_test.go"
for round in 1 2 3 4 5 6 7 8; do
    LENS_BITS_FIRST=$((1-round%2)) "$work/suite.test" -test.run '^$' \
        -test.bench '^BenchmarkPresence' -test.benchtime 100ms \
        -test.benchmem -test.cpu 1 > "$work/round-$round.txt"
done
```

On macOS or Linux, reuse the temporary directory above to run the supplementary CPU comparisons.

```sh
cp ./benchmarks/presence/testdata/cpu_test.go "$work/cpu_test.go"
go run ./benchmarks/presence/run.go -local -source > "$work/local_test.go"
go test -tags lenscpuprobe -count=1 -cpu=1 -v -run '^TestProcessCPU$' \
    "$work/fixtures_test.go" "$work/cpu_test.go"
go test -tags lenscpuprobe -count=1 -cpu=1 -v -run '^Test(Process|Output)CPU$' \
    "$work/local_test.go" "$work/cpu_test.go"
```

Each `CPU` line reports the optional field count, present field count, stage, pair number, and CPU ns/op for flags and bits in that order. Odd pairs run flags first, even pairs run packed bits first.
