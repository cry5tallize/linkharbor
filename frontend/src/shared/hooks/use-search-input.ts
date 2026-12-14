import { useRef, useState, type ChangeEvent, type CompositionEvent } from 'react';

export function useSearchInput(value: string, commit: (value: string) => void) {
  const composing = useRef(false);
  const [draft, setDraft] = useState<string>();

  return {
    value: draft ?? value,
    onCompositionStart() {
      composing.current = true;
    },
    onCompositionEnd(event: CompositionEvent<HTMLInputElement>) {
      composing.current = false;
      setDraft(undefined);
      if (event.currentTarget.value !== value) commit(event.currentTarget.value);
    },
    onChange(event: ChangeEvent<HTMLInputElement>) {
      const next = event.target.value;
      if (composing.current) setDraft(next);
      else if (next !== value) commit(next);
    },
  };
}
