import { useCallback, useEffect, useRef } from "react";

/**
 * Answers can arrive in any order. Call the returned function when a request starts; it gives a check
 * that tells, once the answer is there, whether this is still the newest request.
 */
export function useLatest() {
  const newest = useRef(0);
  return useCallback(() => {
    const id = ++newest.current;
    return () => id === newest.current;
  }, []);
}

/** Tells whether the component is still on screen, for work that goes on after an answer. */
export function useMounted() {
  const mounted = useRef(false);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  return mounted;
}
