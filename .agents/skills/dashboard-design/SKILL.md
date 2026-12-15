---
name: dashboard-design
description: Clean, honest dashboard UI guidelines for web analytics screens — KPI cards, charts, heatmaps, bullet graphs, comparison periods, ranked breakdowns, date range pickers, filters, empty and loading states, wide and phone layouts, plus a visual QA pass. Use when designing, building, or critiquing campaign analytics, SMS delivery metrics, click attribution, cost tracking, or OTP health dashboards.
---

# Dashboard Design

A dashboard answers **one question per screen at first glance** (e.g., "Is OTP delivery healthy right now?", "Which SMS campaign and audience segment drove the best human CTR?"), highlights what needs attention, and puts the action one click away.

## Leading Principles

- **First glance:** What a reader gets in 3 seconds without hovering. Design for it first.
- **Monitor:** The reader's sequence: overview -> what needs attention -> closer look -> act. Problems are found in a glance, with each action beside it.
- **Quiet:** Calm until something is wrong. Grey and one entity hue for healthy data; bright or warm colour only on what needs attention.
- **Wordless:** Names, numbers, units, and one- or two-word baselines on screen, plus compact numeric facts ("CTR 4.2% · 1,420 clicks"); explanations live in tooltips. Zero explanatory sentences outside tooltips and empty states.
- **Honest:** A number is the same everywhere it appears, estimates are labelled, and a tiny base never shouts.

## Build or Redesign Workflow

1. **Name the question:** Write the screen's single question, the 3-6 numbers that answer it, the numeric problem thresholds (e.g., "OTP failure rate > 2%", "Provider balance < 5M IRR"), and the action for each problem. Seed a fixed fixture that triggers every problem and write its expected totals before building UI.
2. **Pick the right visual encoding:** Use position or bar length for quantities, a heatmap only for a 2D grid (e.g., hour-of-day vs. day-of-week clicks), a bullet graph against a target, and a sparkline for short history.
3. **Lay out the hierarchy:** Header (title, date range, filter) -> KPI cards -> main view (answer/problem view) -> breakdowns (city, gender, age bucket, custom attributes) -> detail lists. Most important metrics lead at the reading origin (top-right for Persian RTL layouts, top-left for LTR).
4. **Set semantic design tokens:** Define light and dark colour tokens before building components.
5. **Design every state:** Loading, stale (old data while refreshing), error, empty, tiny data (small sample size), and partial/estimated data (e.g., pending DLR reconciliation).
6. **Run the QA pass:** Verify known totals match across cards and tables, audit sentence count (zero outside tooltips/empty states), check visual salience (the eye lands on problems first), and inspect responsive layouts (wide desktop, laptop, mobile).

## Critique Workflow

When reviewing an analytics screen or mockup, answer in this order:
1. **Verdict** in one plain line.
2. **What works:** 2-4 concrete specifics.
3. **Issues ranked by harm:** Honesty (disagreeing totals, misleading deltas or unlabelled bot clicks) -> Salience (problems visually buried) -> Hierarchy -> Excess text -> Component smells -> Polish.

## Rules That Apply Everywhere

- **Colour follows the entity:** One primary hue for traffic/clicks, one for cost/money; a warm or red hue ONLY for problems or bad changes on a meaningful base. Never rely on red/green alone.
- **Context:** Every headline KPI answers "compared to what?" with one baseline (previous period, target, or campaign average).
- **Numbers:** Tabular numerals (`font-variant-numeric: tabular-nums`); compact on axes (`12k`, `4.5M`); exact in tooltips; `<0.1%` below 0.1%; `—` for no data, never a fake `0` or `0%`.
- **Comparison:** Previous period is a grey or dashed line; an unfinished period is drawn dashed. A base under ~5 reads "was 1" in grey rather than a dramatic `-100%`. Flip green/red polarity for lower-is-better metrics (cost per click, failure rate, opt-out rate); keep neutral volume metrics grey.
- **Say it once:** A number shown in two places must strictly agree.
- **RTL Adaptation (Iranian Admin UI):** When building Persian interfaces, mirror layout hierarchy, table alignment, and icon-label order cleanly for RTL, while keeping Latin identifiers, phone numbers (`+989...`), and short URLs strictly LTR (`dir="ltr"`).
