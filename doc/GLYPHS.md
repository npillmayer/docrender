# From selected lines to positioned glyphs

Use [render.BuildFragmentResult](../../typography/render/result.go) to capture
one selected `layout.Fragment`. It takes explicit `TextPaint` and a
`GlyphOrderer`. The [page bridge](PAINT.md#joining-a-paragraph-to-its-children)
supplies these from the prepared group and the caller. For a single fragment
see [how to inspect glyph positions](../../typography/render/README.md#capture-and-inspect-a-fragment).

Layout has already selected line breaks, line boxes, directional pieces,
discretionary replacements, fonts and inline-block positions. The result
makes the final positions and colors available without reshaping, measuring
text, looking up font files or extracting outlines. An outline proof
(`ParagraphProof`) uses separate outline and identity services.

## How to read a result

| Accessor | Meaning |
| --- | --- |
| `Box()` and `Line(i)` | Logical allocation. Line top and baseline are relative to the fragment. Occupied width and target width can differ. Neither limits the ink. |
| `Glyph(i)` | A glyph ID (GID), a font index, a final local origin and a resolved `color.NRGBA` in physical playback order. A GID identifies a glyph only within its font. |
| `Font(i)` | The selected sized instance and `UnitsToBP` for converting font-unit data, such as outline coordinates. Entries may repeat. |
| `Atomic(i)` | A paragraph-local ID, local border origin, line and insertion boundary `BeforeGlyph`. The child belongs to the selected box tree. |

Line ranges partition the glyph and atomic tables in selected line order. All
indexes are local to one result. A half-open `IndexRange{Start: 3, End: 5}`
selects glyphs 3 and 4 even if their line begins at 2. Invalid lookups return
zero and false. A nil or zero result inspects as empty. A successfully built
empty selection has no baseline or records.

The result owns its numeric and color data. The fragment, processed source,
paint spans and orderer can be released after construction. `RetainedFont`
strongly references **borrowed** face and scale services. Keep them stable
while using the result. Concurrent inspection of records does not make
concurrent use of the services safe.

## How origins are calculated

[Retained traversal](../../typography/render/traversal.go) combines the
selected lines' rebased vertical geometry with the original horizontal
records. A suffix starts at its own vertical origin. There are two separate
advances to track.

1. The line pen starts at line X plus left skip. It follows frozen knots in
   physical order, advancing by each knot's retained width. Glue, silent
   replacements, fill and signed atomic advances all count.
2. Within each nonempty directional text piece, `VisualPermutation` gives the
   physical order of the logical glyph indexes. The service must return each
   index once and leave the borrowed input untouched. The glyph pen starts at
   the piece's X and baseline. For scale `s`, add `(XOffset × s, −YOffset × s)`
   to place each glyph and `(XAdvance × s, −YAdvance × s)` to advance the pen.
   The next knot still starts at its frozen position.

The sign change accounts for Y increasing down the page. Result origins
already include the baseline, shaping offsets and scaling. At playback add
only the [page translation](PAINT.md#a-continued-box-with-an-inline-block).

### A right-to-left mark

Take logical ALEF, SHEVA, BET (`אְב`) with illustrative logical advances
`[600, 0, 500]`, mark offset `(200, 200)` and permutation `[2, 1, 0]`.
At scale 0.01 bp per unit, starting at (10, 20) bp, the mark ends up to the
right of the glyph drawn after it.

| Playback index | Glyph | Origin in bp | Next pen X |
| --- | --- | --- | --- |
| 0 | BET | (10, 20) | 15 |
| 1 | SHEVA | (17, 18) | 15 |
| 2 | ALEF | (15, 20) | 21 |

Sorting by X, reversing for RTL again or recomputing advances from PDF widths
would change this output. An inline-block with a negative advance can also
move the next pen left. For example, a knot at X = 30 with width −3 leaves
the next knot at 27. Use the retained boundary to schedule the child's entry.

## How a glyph gets its foreground

`TextPaint.Default` covers gaps. Its zero value is transparent. Set `A: 255`
for opaque black. Uniform paint needs no source mapping. With spans, use
nonempty, ordered, nonoverlapping UTF-8 byte ranges on scalar boundaries in
the **complete processed paragraph**, including when painting a continuation.

[PaintSources](../../typography/render/paint_sources.go) supplies temporary
associations during construction. These cases expose different mistakes.

- If ALEF and its mark share scalar anchor 0 while BET has anchor 2,
  their paint comes from bytes 0, 0 and 4. Colors follow the physical
  permutation along with the glyphs.
- If `ffi` in `office` shapes to one glyph, it receives the color at its
  anchor. An internal style boundary cannot split that glyph.
- In `co\u00ADoperate` broken as `co-` and `operate`, the selected hyphen
  maps to byte 2. The suffix starts at paragraph byte 4 even though its
  local index is 0. Silent material emits no glyph. An unknown generated
  spelling can fail when varying paint requires a mapping.

No source string, cluster graph, original direction or replacement spelling
survives in the result. The drawing data alone cannot recover reading order
or source text.

## Passing the range to a target

[PaintFragmentGlyphs](../pdf/fragment.go) skips fully transparent glyphs
before binding fonts. [FragmentGlyphs](../adapter/typography/glyphs.go)
captures every selected font, including invisible runs that a rewrite could
recolor. It groups adjacent glyphs only while font index and color agree.
Both take a translation in big points and honor the exact supplied range.
Neither draws atomic interiors. Use the page bridge for those.

See [ordering and mapping tests](../../typography/render/result_test.go)
and [PDF range tests](../pdf/fragment_test.go). From the docrender root run

```sh
(cd ../typography && go test ./render)
go test ./pdf -run '^TestFragmentPDF'
go test ./adapter/typography
```
