import { readonly, ref } from 'vue';

export type SendToKindleFile = {
  id: string;
  format: string;
};

export type BookQuickAction =
  | {
      kind: 'shelves';
      bookId: string;
      bookTitle: string;
      onChanged?: () => void;
    }
  | {
      kind: 'kindle';
      bookId: string;
      bookTitle: string;
      files: SendToKindleFile[];
      maxAttachmentBytes: number;
      senderAddress: string;
    }
  | {
      kind: 'delete';
      bookId: string;
      bookTitle: string;
      bookAuthors?: string;
      onDeleted?: (bookId: string) => void;
    };

const activeAction = ref<BookQuickAction | null>(null);

export function openShelvesModal(
  payload: Omit<Extract<BookQuickAction, { kind: 'shelves' }>, 'kind'>,
) {
  activeAction.value = { kind: 'shelves', ...payload };
}

export function openSendToKindleModal(
  payload: Omit<Extract<BookQuickAction, { kind: 'kindle' }>, 'kind'>,
) {
  activeAction.value = { kind: 'kindle', ...payload };
}

export function openDeleteBookModal(
  payload: Omit<Extract<BookQuickAction, { kind: 'delete' }>, 'kind'>,
) {
  activeAction.value = { kind: 'delete', ...payload };
}

export function closeBookQuickAction() {
  activeAction.value = null;
}

export function useBookQuickActionsState() {
  return {
    activeAction: readonly(activeAction),
    close: closeBookQuickAction,
  };
}
