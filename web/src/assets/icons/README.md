# Icons

Local copies of [Lucide](https://lucide.dev) icons, so the UI needs no CDN,
icon font or network request at runtime.

- Source: https://github.com/lucide-icons/lucide (`icons/` directory)
- Version: `1.90.0` (git tag)
- Licence: ISC, with portions under MIT. See [LICENSE](./LICENSE).
- Style: 24x24 grid, `stroke="currentColor"`, stroke width 2, so icons follow
  the active light/dark theme.

## Usage

```vue
<Icon name="cpu" :size="20" />
```

`name` is the SVG file name without the extension. The `Icon` component
(`src/components/Icon.vue`) bundles every `*.svg` in this folder at build time
and inlines it, so only files kept here ship in the binary.

## Adding or updating an icon

```sh
curl -fsSL -o web/src/assets/icons/<name>.svg \
  https://raw.githubusercontent.com/lucide-icons/lucide/<tag>/icons/<name>.svg
```

Drop in any other SVG the same way. It will be picked up automatically, but it
should use `currentColor` (and ideally the same stroke style) to follow the
theme and look consistent. Mind the licence of any non-Lucide icon.

## Included icons

arrow-down, arrow-up, clock, container, cpu, download, file, file-plus,
file-text, folder, folder-plus, hard-drive, house, layout-dashboard, lock, log-out,
memory-stick, menu, monitor, moon, network, package, panel-left-close,
panel-left-open, pencil, pin, play, plug, power, refresh-cw, rotate-cw, save, server,
settings, square, sun, terminal, text-cursor-input, trash-2, triangle-alert, unplug, user, users, x
