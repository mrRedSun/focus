/** The page's sections. The ids are link targets (/about#blocking): keep them stable. */
export const sections = [
  { id: "path", title: "The whole path" },
  { id: "which-website", title: "Which server is which website?" },
  { id: "what-counts", title: "What counts as a minute" },
  { id: "who-is-who", title: "Who is who?" },
  { id: "blocking", title: "Blocking" },
  { id: "limits", title: "When it is late or wrong" },
  { id: "not-counted", title: "Reddit isn't counted: what to check" },
] as const;

export type SectionId = (typeof sections)[number]["id"];
