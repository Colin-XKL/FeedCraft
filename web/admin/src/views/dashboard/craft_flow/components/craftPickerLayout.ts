import type { CSSProperties } from 'vue';

/** Keep the dialog off the viewport edges so the title and footer stay visible. */
export const craftPickerViewportInsetPx = 32;

/** Card grid cap used on tall screens. */
export const craftPickerListMaxPx = 500;

/**
 * Space outside the scrolling card grid: modal header and footer, body padding,
 * search field, and tabs. Includes a few pixels of slack so the footer stays
 * inside short viewports when the natural chrome is about 263px.
 */
export const craftPickerChromePx = 271;

export function craftPickerModalStyle(): CSSProperties {
  return {
    display: 'inline-flex',
    flexDirection: 'column',
    maxHeight: `calc(100vh - ${craftPickerViewportInsetPx}px)`,
    verticalAlign: 'middle',
  };
}

export function craftPickerModalBodyStyle(): CSSProperties {
  return {
    minHeight: '0',
    overflow: 'auto',
  };
}

export function craftPickerListMaxHeight(): string {
  const reserved = craftPickerViewportInsetPx + craftPickerChromePx;
  return `min(${craftPickerListMaxPx}px, calc(100vh - ${reserved}px))`;
}
