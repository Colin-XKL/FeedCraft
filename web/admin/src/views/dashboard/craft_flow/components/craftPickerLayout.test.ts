import { describe, expect, it } from 'vitest';
import { compileTemplate, parse } from 'vue/compiler-sfc';
import {
  craftPickerChromePx,
  craftPickerListMaxHeight,
  craftPickerListMaxPx,
  craftPickerModalBodyStyle,
  craftPickerModalStyle,
  craftPickerViewportInsetPx,
} from '@/views/dashboard/craft_flow/components/craftPickerLayout';
import craftListSource from '@/views/dashboard/craft_flow/components/CraftList.vue?raw';
import craftPickerModalSource from '@/views/dashboard/craft_flow/components/CraftPickerModal.vue?raw';

function compiledTemplate(filename: string, source: string) {
  const { descriptor, errors } = parse(source);
  expect(errors).toHaveLength(0);
  const compiled = compileTemplate({
    id: filename,
    filename,
    source: descriptor.template?.content ?? '',
  });
  expect(compiled.errors).toHaveLength(0);
  return compiled.code;
}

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

  it('applies those styles from the modal and the card list', () => {
    const modal = compiledTemplate(
      'CraftPickerModal.vue',
      craftPickerModalSource
    );
    expect(modal).toContain('"modal-style": _ctx.craftPickerModalStyle()');
    expect(modal).toContain('"body-style": _ctx.craftPickerModalBodyStyle()');

    const list = compiledTemplate('CraftList.vue', craftListSource);
    expect(list).toContain('maxHeight: _ctx.craftPickerListMaxHeight()');
  });
});
