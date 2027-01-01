import type { CheckResult, WishForm } from '~/types/wishlist';
import type { AddBookRow } from '~/utils/addBookRows';
import { wishFulfilled } from '~/utils/wishes';

/** `good` is news to act on, `some` needs a look, and `quiet` changes nothing. */
export type VerdictTone = 'good' | 'some' | 'quiet' | 'bad';
export type Verdict = {
  tone: VerdictTone;
  icon: string;
  title: string;
  detail?: string;
};

/** Joins numbers as "1", "1 and 2", or "1 to 3 and 5". */
function numberList(numbers: number[]): string {
  const parts: string[] = [];
  for (let i = 0; i < numbers.length; i += 1) {
    let end = i;
    while (numbers[end + 1] === numbers[end]! + 1) end += 1;
    if (end - i >= 2) {
      parts.push(`${numbers[i]} to ${numbers[end]}`);
      i = end;
    } else parts.push(String(numbers[i]));
  }
  if (parts.length < 2) return parts.join('');
  return `${parts.slice(0, -1).join(', ')} and ${parts.at(-1)}`;
}

export function seriesText(series: CheckResult['series']): string {
  if (!series) return '';
  const book =
    series.number === null
      ? `Part of ${series.name}.`
      : `Book ${series.number} of ${series.name}.`;
  return series.owned.length
    ? `${book} You have ${numberList(series.owned)}.`
    : book;
}

function checkedVerdict(row: AddBookRow): Verdict {
  const owned = row.check?.owned;
  const wish = row.wish;
  if (wish && !wishFulfilled(wish, owned)) {
    const has = !owned
      ? seriesText(row.check?.series)
      : owned.otherEdition || (wish.form === 'ebook' && owned.hasEbook)
        ? 'You have another edition.'
        : owned.hasPrint
          ? 'You have this in print.'
          : owned.hasEbook
            ? 'You have the ebook.'
            : '';
    return row.status === 'wished'
      ? {
          tone: 'good',
          icon: 'lucide:bookmark-plus',
          title: 'On your wishlist',
          detail: has,
        }
      : {
          tone: 'some',
          icon: 'lucide:bookmark',
          title: 'On your wishlist',
          detail: has,
        };
  }
  const still = wish ? ' It is still on your wishlist.' : '';
  if (!owned)
    return {
      tone: 'good',
      icon: 'lucide:book-dashed',
      title: 'You don’t have this',
      detail: seriesText(row.check?.series),
    };
  if (owned.otherEdition)
    return {
      tone: 'some',
      icon: 'lucide:copy',
      title: 'You have another edition',
      detail: still.trim(),
    };
  if (owned.hasPrint)
    return {
      tone: 'quiet',
      icon: 'lucide:check',
      title: 'You have this in print',
      detail:
        (owned.hasEbook ? 'You have the ebook too.' : 'No ebook yet.') + still,
    };
  if (owned.hasEbook)
    return {
      tone: 'some',
      icon: 'lucide:tablet-smartphone',
      title: 'You have the ebook',
      detail: `No paper copy yet.${still}`,
    };
  return {
    tone: 'some',
    icon: 'lucide:library',
    title: 'In the library',
    detail: 'No paper copy or ebook is recorded.',
  };
}

/** What a scan found, in the words of the card at the top of the list. */
export function scanVerdict(row: AddBookRow): Verdict {
  const taken = row.takenWishes?.length ? ' Taken off your wishlist.' : '';
  switch (row.status) {
    case 'checked':
    case 'wished':
      return checkedVerdict(row);
    case 'added':
      return {
        tone: 'good',
        icon: 'lucide:book-plus',
        title: 'Added to library',
        detail: `${row.physical ? 'As a physical copy.' : ''}${taken}`.trim(),
      };
    case 'marked':
      return {
        tone: 'good',
        icon: 'lucide:check',
        title: 'Physical copy marked',
        detail:
          `${row.book?.hasEbook ? 'You already had the ebook.' : ''}${taken}`.trim(),
      };
    case 'already':
    case 'kept':
    case 'replaced':
      return {
        tone: 'quiet',
        icon: 'lucide:check',
        title: 'Already in the library',
        detail: 'You have this on paper. Nothing changed.',
      };
    case 'review':
      return { tone: 'some', icon: 'lucide:copy', title: 'You may have this' };
    case 'notFound':
      return {
        tone: 'bad',
        icon: 'lucide:search-x',
        title: 'No details found',
        detail: row.checking
          ? 'We couldn’t find a book with this ISBN, so we can’t tell if you have it.'
          : 'We couldn’t find a book with this ISBN.',
      };
    case 'offline':
      return {
        tone: 'some',
        icon: 'lucide:cloud-off',
        title: 'No signal',
        detail: row.wantLater
          ? 'Saved. Delb adds it to your wishlist if you don’t have it.'
          : `Saved. Delb ${row.checking ? 'checks' : 'adds'} it when you’re back online.`,
      };
    case 'failed':
      return {
        tone: 'bad',
        icon: 'lucide:circle-alert',
        title: 'Something went wrong',
        detail: row.note,
      };
    case 'adding':
      return {
        tone: 'quiet',
        icon: 'lucide:loader-circle',
        title: 'Adding…',
      };
    default:
      return {
        tone: 'quiet',
        icon: 'lucide:loader-circle',
        title: row.checking ? 'Checking…' : 'Looking it up…',
        detail: 'You can scan the next book.',
      };
  }
}

export type WantOption = {
  label: string;
  form: WishForm;
  thisEdition: boolean;
  primary: boolean;
};

/** The wishes that a checked book offers, besides the ones already made. */
export function wantOptions(row: AddBookRow): WantOption[] {
  if (row.status !== 'checked') return [];
  const owned = row.check?.owned;
  if (row.wish) {
    // A print and an ebook wish can stand side by side.
    const { form } = row.wish;
    const others = row.check?.otherWishForms ?? [];
    if (form === 'any' || others.length) return [];
    if (form === 'print')
      return owned?.hasEbook
        ? []
        : [
            {
              label: 'Want the ebook too',
              form: 'ebook',
              thisEdition: false,
              primary: false,
            },
          ];
    return owned?.hasPrint
      ? []
      : [
          {
            label: 'Want in print too',
            form: 'print',
            thisEdition: false,
            primary: false,
          },
        ];
  }
  if (!owned || (!owned.hasPrint && !owned.hasEbook))
    return [
      { label: 'Want it', form: 'any', thisEdition: false, primary: true },
    ];
  if (!owned.hasPrint)
    return [
      {
        label: 'Want in print',
        form: 'print',
        thisEdition: false,
        primary: true,
      },
    ];
  const options: WantOption[] = [];
  if (owned.otherEdition || !owned.sameEdition)
    options.push({
      label: 'Want this edition',
      form: 'print',
      thisEdition: true,
      primary: owned.otherEdition,
    });
  if (!owned.hasEbook && !owned.otherEdition)
    options.unshift({
      label: 'Want the ebook',
      form: 'ebook',
      thisEdition: false,
      primary: false,
    });
  return options;
}

/** Whether buying this book adds something that the library lacks. */
export function canBuy(row: AddBookRow): boolean {
  if (row.status !== 'checked') return false;
  const owned = row.check?.owned;
  return (
    !owned?.hasPrint ||
    owned.otherEdition ||
    (!!row.wish?.thisEdition && row.wish.form !== 'ebook')
  );
}
