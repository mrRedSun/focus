# Flags

Unchanged copies of `flags/4x3/*.svg` for the 195 countries in `../data.go`,
from [flag-icons](https://github.com/lipis/flag-icons) 7.9.0 (MIT, see
[LICENSE](LICENSE)), npm package `flag-icons@7.9.0`, integrity
`sha512-xI+DWCqwN7gDPcy9at1KzCOge0u3hIXKLEGmS81HYX62Vt5UCnIcp79OEWR+Y82ph8qdxags+llZfJPoEOuwRg==`.

The lists of similar flags in `../similar.go` were computed from these files,
drawn at 32 × 24 pixels in CIELAB. The distance of two flags is the sum of

- the mean colour difference of the same spot, also with one flag mirrored or
  turned upside down (8 more points then);
- the mean difference of their edge maps, blurred by one pixel (shape);
- the mean difference of each colour to the nearest one in the other flag, in
  both directions (palette).

Each list holds the six nearest flags. When a flag changes, compute its list
again or edit it by hand.

To update, copy the same files from a newer version, change the version and
integrity here, and run `go test ./internal/countries`: it refuses scripts,
event handlers, external references and anything that names the country.
