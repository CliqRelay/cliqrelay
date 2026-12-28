// CliqRelay Guide PDF Template
// Standalone test: place data.json + logo.png + images alongside, then run:
//   typst compile --font-path . guide.typ output.pdf

#let data = json("data.json")
#let g = data.guide
#let steps = data.steps
#let theme = if "theme" in data { data.theme } else { (:) }

// -------- Colors (matching frontend Tailwind palette) --------
#let foreground = oklch(18%, 1%, 250deg)
#let muted-fg = oklch(50%, 1.5%, 250deg)
#let muted-bg = oklch(97%, 0.5%, 250deg)
#let border-color = oklch(92%, 0.8%, 250deg)
#let indicator-yellow = rgb("#eab308")

// Canvas alert colors (Tailwind equivalents)
#let tip-bg = rgb("#EFF6FF")
#let tip-border = rgb("#3B82F6")
#let tip-fg = rgb("#1D4ED8")
#let callout-bg = rgb("#F9FAFB")
#let callout-border = rgb("#6B7280")
#let callout-fg = rgb("#374151")
#let alert-bg = rgb("#FEF2F2")
#let alert-border = rgb("#EF4444")
#let alert-fg = rgb("#B91C1C")
#let code-bg = rgb("#F8FAFC")
#let code-header-bg = rgb("#F1F5F9")
#let code-border = rgb("#E2E8F0")

// -------- Theme (optional, injected by branded exports) --------
#let accent-color = if "accent_color" in theme { rgb(theme.accent_color) } else { foreground }
#let hide-watermark = if "hide_watermark" in theme { theme.hide_watermark } else { false }
#let custom-logo = if "logo_file" in theme { theme.logo_file } else { none }
#let accent-stroke = if "accent_color" in theme { 1.5pt } else { 1pt }

// -------- Logo --------
#let default-logo = image("logo.png", height: 64pt)

// -------- Page Setup --------
#set page(paper: "a4", margin: (top: 1.8cm, bottom: 1.8cm, left: 2cm, right: 2cm))
#set text(font: "Inter", size: 11pt, fill: foreground)
#set page(footer: context {
  grid(
    columns: (1fr, auto),
    align(left, text(size: 8pt, fill: muted-fg, if hide-watermark { "" } else { "Made with CliqRelay" })),
    align(right, text(size: 8pt, fill: muted-fg, counter(page).display())),
  )
})

// -------- Guide Header (centred on first page) --------
#align(center + horizon, [
  #if custom-logo != none { image(custom-logo, height: 64pt) } else { default-logo }
  #v(8pt)
  #text(size: 18pt, weight: "bold", g.title)
  #if g.description != none {
    v(4pt)
    text(size: 10pt, fill: muted-fg, g.description)
  }
  #v(4pt)
  #text(size: 9pt, fill: muted-fg, "Steps: " + str(g.step_count) + "  ·  Duration: " + g.duration + "  ·  Created on: " + g.created_at)
  #if "accent_color" in theme {
    v(10pt)
    line(length: 55%, stroke: 2.5pt + accent-color)
  }
])
#pagebreak()

// -------- Helper Functions --------

#let max-image-height = 9cm

#let step-number(n) = {
  circle(
    radius: 12pt,
    fill: white,
    stroke: accent-stroke + accent-color,
    text(size: 10pt, weight: "bold", fill: accent-color, str(n)),
  )
}

#let screenshot-block(media, target) = {
  if media == none { return }
  let has-overlay = target != none and target.click_x != none and target.click_y != none and target.viewport_width != none and target.viewport_height != none and target.viewport_width > 0 and target.viewport_height > 0
  let has-dims = "width" in media and "height" in media and media.width != none and media.height != none and media.width > 0 and media.height > 0
  block(width: 100%, above: 0pt, below: 0pt)[
    #set align(center)
    #layout(size => {
      let drawn-width = size.width
      let img = image(media.file_name, width: 100%)
      if has-dims {
        drawn-width = calc.min(size.width, max-image-height * (media.width / media.height))
        img = image(media.file_name, width: drawn-width)
      } else if not has-overlay {
        drawn-width = auto
        img = image(media.file_name, height: max-image-height)
      }
      block(width: drawn-width, above: 0pt, below: 0pt, stroke: 1pt + border-color, radius: 4pt, inset: 0pt)[
        #img
        #if has-overlay {
          let rx = target.click_x / target.viewport_width * 100%
          let ry = target.click_y / target.viewport_height * 100%
          place(top + left, dx: rx - 10pt, dy: ry - 10pt,
            circle(radius: 10pt, stroke: 1.5pt + indicator-yellow, fill: indicator-yellow.transparentize(80%)),
          )
        }
      ]
    })
  ]
}

#let notes-block(note-text) = {
  if note-text == none { return }
  block(fill: muted-bg, inset: 8pt, radius: 4pt, breakable: true, above: 0pt, below: 0pt,
    text(size: 10pt, fill: foreground, note-text),
  )
}

#let canvas-header(heading) = {
  block(above: 0pt, below: 0pt)[
    #align(center, text(size: 14pt, weight: "bold", fill: muted-fg, heading))
    #v(8pt)
  ]
}

#let canvas-alert(type, heading, body, media) = {
  let (icon, bg, border, fg) = {
    if type == "tip" { ("\u{2139}", tip-bg, tip-border, tip-fg) }
    else if type == "callout" { ("\u{201C}", callout-bg, callout-border, callout-fg) }
    else if type == "alert" { ("\u{26A0}", alert-bg, alert-border, alert-fg) }
    else { ("", white, border-color, foreground) }
  }
  let icon-column-width = 22.5pt
  block(width: 100%, fill: bg, stroke: (left: 4pt + border), radius: 4pt, breakable: true,
    above: 0pt, below: 0pt,
    inset: (top: 10pt, bottom: 10pt, left: 12pt, right: 10pt))[
    #block(breakable: false, above: 0pt, below: 0pt)[
      #grid(columns: (icon-column-width, 1fr), gutter: 8pt,
        { set text(fill: fg, size: 22pt); icon },
        [
          #if heading != none {
            set text(fill: fg, size: 11pt, weight: "bold")
            heading
          }
        ],
      )
    ]
    #if body != none {
      v(6pt)
      block(breakable: true, above: 0pt, below: 0pt, inset: (left: icon-column-width + 8pt))[
        #set text(fill: fg, size: 10pt)
        #body
      ]
    }
    #if media != none {
      v(10pt)
      block(breakable: false, above: 0pt, below: 0pt)[
        #screenshot-block(media, none)
      ]
    }
  ]
}

#let canvas-code(caption, language, code) = {
  let lang = if language != none and language != "" { language } else { "plaintext" }
  block(
    width: 100%,
    breakable: true,
    fill: code-bg,
    stroke: 1pt + code-border,
    radius: 4pt,
    inset: 0pt,
    above: 0pt,
    below: 0pt,
  )[
    #block(
      width: 100%,
      sticky: true,
      fill: code-header-bg,
      stroke: (bottom: 1pt + code-border),
      inset: (x: 10pt, y: 6pt),
      above: 0pt,
      below: 0pt,
    )[
      #grid(
        columns: (1fr, auto),
        gutter: 8pt,
        align(left, text(size: 9pt, weight: "bold", fill: foreground,
          if caption != none { caption } else { "" },
        )),
        align(right, text(size: 8pt, weight: "bold", fill: muted-fg, upper(lang))),
      )
    ]
    #block(width: 100%, inset: 8pt, above: 0pt, below: 0pt)[
      #show raw.where(block: true): set block(above: 0pt, below: 0pt)
      #set text(font: "DejaVu Sans Mono", size: 7pt)
      #raw(code, block: true, lang: lang)
    ]
  ]
}

#let step-card(n, step) = {
  block(stroke: 1pt + border-color, radius: 8pt, inset: 12pt, breakable: true, above: 0pt, below: 0pt)[
    #block(breakable: false, above: 0pt, below: 0pt)[
      #grid(columns: (auto, 1fr), gutter: 8pt,
        step-number(n),
        [
          #v(7pt)
          #text(size: 12pt, weight: "bold",
            if step.action_text != none { step.action_text } else { "Step " + str(n) },
          )
        ],
      )
      #v(10pt)
      #screenshot-block(step.media, step.target_element)
    ]
    #if step.notes != none {
      v(10pt)
      notes-block(step.notes)
    }
  ]
}

#let empty-state = {
  align(center + horizon,
    block(width: 100%, height: 120pt, stroke: (paint: border-color, thickness: 2pt, dash: "dashed"),
      radius: 8pt, fill: muted-bg, inset: 20pt,
      text(size: 12pt, fill: muted-fg, "No steps yet"),
    ),
  )
}

// -------- Main Render Loop --------
#if steps.len() == 0 {
  empty-state
}
#let step-num = 0
#let is-first-step = true
#for step in steps {
  if is-first-step {
    is-first-step = false
  } else {
    v(16pt)
  }
  if step.type == "interaction" {
    step-num = step-num + 1
    step-card(step-num, step)
  } else if step.type == "canvas" {
    let cc = step.canvas_content
    if cc != none {
      if cc.type == "header" {
        canvas-header(
          if cc.heading_text != none { cc.heading_text } else { "" },
        )
      } else if cc.type == "code" {
        canvas-code(
          cc.caption,
          cc.language,
          if cc.code != none { cc.code } else { "" },
        )
      } else {
        canvas-alert(cc.type, cc.heading_text, cc.body_text, step.media)
      }
    }
  }
}
