import { describe, expect, it } from 'vitest';
import {
  craftPickerChromePx,
  craftPickerListMaxHeight,
  craftPickerListMaxPx,
  craftPickerModalBodyStyle,
  craftPickerModalStyle,
  craftPickerViewportInsetPx,
} from '@/views/dashboard/craft_flow/components/craftPickerLayout';

const measuredChromePx = 263;

function listMaxForViewport(viewportHeight: number) {
  return Math.min(
    craftPickerListMaxPx,
    viewportHeight - craftPickerViewportInsetPx - craftPickerChromePx
  );
}

describe('craft picker modal layout', () => {
  it('caps the dialog and scrolls the body instead of the page', () => {
    expect(craftPickerModalStyle()).toEqual({
      display: 'inline-flex',
      flexDirection: 'column',
      maxHeight: 'calc(100vh - 32px)',
      verticalAlign: 'middle',
    });
    expect(craftPickerModalBodyStyle()).toEqual({
      minHeight: '0',
      overflow: 'auto',
    });
    expect(craftPickerListMaxHeight()).toBe('min(500px, calc(100vh - 303px))');
  });

  it('keeps the footer inside the short viewports from COL-56', () => {
    [583, 720, 768].forEach((viewport) => {
      expect(
        listMaxForViewport(viewport) + measuredChromePx
      ).toBeLessThanOrEqual(viewport - craftPickerViewportInsetPx);
    });
    expect(listMaxForViewport(900)).toBe(craftPickerListMaxPx);
  });
});
