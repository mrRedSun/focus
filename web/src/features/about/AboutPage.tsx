import { useEffect } from "react";
import { useLocation } from "react-router";
import { PageHeader } from "@/app/PageHeader";
import { SectionNav } from "./components/SectionNav";
import { BlockingSection } from "./sections/BlockingSection";
import { ChecklistSection } from "./sections/ChecklistSection";
import { LimitsSection } from "./sections/LimitsSection";
import { MinutesSection } from "./sections/MinutesSection";
import { PathSection } from "./sections/PathSection";
import { PeopleSection } from "./sections/PeopleSection";
import { WebsiteSection } from "./sections/WebsiteSection";

/** Scrolls to the section in the URL; the page loads lazily, so the browser cannot do it. */
function useScrollToHash() {
  const { hash, key } = useLocation();
  useEffect(() => {
    if (hash) document.getElementById(hash.slice(1))?.scrollIntoView();
  }, [hash, key]);
}

export function AboutPage() {
  useScrollToHash();
  return (
    <>
      <PageHeader title="About" description="How focus counts minutes, and how it knows the device and the website." />
      <div className="2xl:grid 2xl:grid-cols-[11rem_minmax(0,1fr)] 2xl:gap-x-12">
        <SectionNav />
        <div className="grid min-w-0 gap-12">
          <PathSection />
          <WebsiteSection />
          <MinutesSection />
          <PeopleSection />
          <BlockingSection />
          <LimitsSection />
          <ChecklistSection />
        </div>
      </div>
    </>
  );
}
