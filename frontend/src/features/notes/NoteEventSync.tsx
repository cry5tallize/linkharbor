import { useEffect } from 'react';
import { Events } from '@wailsio/runtime';
import { useQueryClient } from '@tanstack/react-query';
import { touchCovers } from '@/shared/cover-store';
export function NoteEventSync() {
  const client = useQueryClient();
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | undefined;
    const off = Events.On('notes:changed', (event) => {
      touchCovers(typeof event.data === 'string' ? event.data : '');
      if (!event.data) void client.invalidateQueries({ queryKey: ['notes'] });
      if (timer) return;
      timer = setTimeout(() => {
        timer = undefined;
        void client.invalidateQueries({ queryKey: ['workspace'] });
        void client.invalidateQueries({ queryKey: ['note-cover-stats'] });
      }, 100);
    });
    return () => {
      off();
      clearTimeout(timer);
    };
  }, [client]);
  return null;
}
