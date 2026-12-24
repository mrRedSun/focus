/** A star cut from the same block as the lettering; dark until it is earned. */
export function Star({ lit, className }: { lit: boolean; className?: string }) {
  return (
    <svg viewBox="0 0 24 24" className={className ? `ar-star ${className}` : "ar-star"} data-lit={lit} aria-hidden>
      <path d="M12 1.5L15.2 8.4L22.5 9.2L17 14.2L18.6 21.6L12 17.8L5.4 21.6L7 14.2L1.5 9.2L8.8 8.4Z" />
    </svg>
  );
}
