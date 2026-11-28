# Default piece artwork

These six 64x64 PNGs are the monochrome source sprites for the default pixel
theme. The renderer classifies each pixel as outline, shade or fill and tints
those tones for white and black pieces, so only one file per piece type is
needed.

They were split from the white row of `assets/chess-set-updated.png`:

1. Crop each piece to its visible bounding box (luminance > 12).
2. Bottom-centre it in a common 162x174 frame so the pieces keep their relative
   sizes.
3. Make the black background transparent and clear the background colour noise.
4. Resize to 64x64 with a box filter.

`assets/chess-set-light-mode.png` contains the same silhouettes on a light
checkerboard background. The dark sheet is used for these masters because its
black background segments cleanly; the light sheet is kept as a reference and
as a possible source for a future light-terminal theme.

The renderer downsamples these masters for the larger sprite grids. At the
small grids (5x4 through 12x10) the literal reduction loses too much of the
silhouette, so those tiers use hand-tuned masks that keep the cross, crown,
battlements, mitre and horse head readable. Both kinds of sprite use the same
tone levels and palettes.

To replace the theme, add another set of six masters under `assets/pieces/` and
point `mustLoadPieceTheme` at that directory.
