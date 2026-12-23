import { useEffect, useState } from "react";
import { Link } from "react-router";
import { cn } from "@/lib/utils";
import { sections, type SectionId } from "../sections";

/** The section whose heading was last scrolled past. */
function useCurrentSection(): SectionId {
  const [current, setCurrent] = useState<SectionId>(sections[0].id);
  useEffect(() => {
    const update = () => {
      const passed = sections.filter((s) => (document.getElementById(s.id)?.getBoundingClientRect().top ?? Infinity) < 160);
      const atEnd = window.scrollY > 0 && window.innerHeight + window.scrollY >= document.documentElement.scrollHeight - 2;
      setCurrent((atEnd ? sections.at(-1) : passed.at(-1))?.id ?? sections[0].id);
    };
    window.addEventListener("scroll", update, { passive: true });
    return () => { window.removeEventListener("scroll", update); };
  }, []);
  return current;
}

/** The section list: a row of links, or a sticky column on wide screens. */
export function SectionNav() {
  const current = useCurrentSection();
  return (
    <nav aria-label="On this page" className="mb-8 2xl:sticky 2xl:top-28 2xl:mb-0 2xl:self-start">
      <ul className="flex flex-wrap gap-x-4 gap-y-2 2xl:grid 2xl:gap-1">
        {sections.map((s) => (
          <li key={s.id}>
            <Link
              to={{ hash: s.id }}
              aria-current={current === s.id ? "true" : undefined}
              className={cn(
                "text-sm text-muted-foreground underline-offset-4 hover:text-foreground max-2xl:underline 2xl:block 2xl:rounded-md 2xl:py-1.5",
                current === s.id && "2xl:font-medium 2xl:text-foreground",
              )}
            >
              {s.title}
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  );
}
