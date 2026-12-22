import { useUserSettingsStore } from '~/stores/userSettings';
import { computed } from 'vue';
import {
  bookFieldCatalog,
  type BookFieldId,
  type BookFieldPreference,
  type BookViewMode,
} from '~/utils/bookFields';

export function useBookViewFields(mode: BookViewMode) {
  const store = useUserSettingsStore();
  const fields = store.settingRef<BookFieldPreference[]>(
    mode === 'grid' ? 'bookGrid.fields' : 'bookList.fields',
  );
  function setVisible(id: BookFieldId, visible: boolean) {
    fields.value = fields.value.map((field) =>
      field.id === id ? { ...field, visible } : field,
    );
  }
  function move(id: BookFieldId, targetId: BookFieldId) {
    const next = [...fields.value];
    const from = next.findIndex((f) => f.id === id);
    const to = next.findIndex((f) => f.id === targetId);
    if (from < 0 || to < 0 || from === to) return;
    const field = next.splice(from, 1)[0];
    if (!field) return;
    next.splice(to, 0, field);
    fields.value = next;
  }
  /** One on/off switch per field, for the search window. */
  const switches = bookFieldCatalog.map(({ id, label }) => ({
    id,
    label,
    model: computed({
      get: () => fields.value.some((f) => f.id === id && f.visible),
      set: (visible: boolean) => setVisible(id, visible),
    }),
  }));
  return { fields, setVisible, move, switches };
}
