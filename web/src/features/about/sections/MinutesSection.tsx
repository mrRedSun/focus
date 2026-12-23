import { InfoCard } from "../components/InfoCard";
import { LiveGroups } from "../components/LiveCard";
import { PageLink, Row, Section } from "../components/Section";
import { describeAudio } from "../describe";
import { MinutesDiagram } from "../diagrams/MinutesDiagram";
import { exampleRules } from "../example";
import { formatBytes } from "@/lib/format";
import type { Group } from "@/features/groups/types";

function thresholds(g: Group) {
  const d = g.detection;
  return (
    <>
      Counts from {formatBytes(d.active_bytes_per_min)} a minute. Fills gaps of up to {d.gap_bridge_min} min. Audio band{" "}
      {describeAudio(g)}
      {d.audio_max_bytes_per_min > 0 &&
        `, music marker valid ${d.exempt_marker_window_min} min, shared lookup valid ${d.foreground_window_min} min`}
      .
    </>
  );
}

export function MinutesSection() {
  return (
    <Section
      id="what-counts"
      lead="A minute counts when a device downloads enough data from the group's addresses in that minute. Music and background audio are the exception."
    >
      <Row
        title="The rules"
        text={
          <>
            <ul>
              <li>
                <strong className="font-semibold">Threshold.</strong> focus adds up the download from the group's addresses.
                If it reaches the group's threshold, the minute is active. Upload does not matter.
              </li>
              <li>
                <strong className="font-semibold">Short gaps.</strong> A short break between two active minutes counts too,
                for example while you read a long post. A longer break does not count at all.
              </li>
              <li>
                <strong className="font-semibold">Two devices.</strong> The same minute on your phone and your laptop is one
                minute.
              </li>
            </ul>
            <p>
              The example uses a threshold of {formatBytes(exampleRules.active_bytes_per_min)}, an audio band up to{" "}
              {formatBytes(exampleRules.audio_max_bytes_per_min)} and gaps of up to {exampleRules.gap_bridge_min} minutes.
              At 20:01 both devices are active, and it is one minute. The gap at 20:02 and 20:03 is filled. The gap from
              20:05 is too long. From 20:08 the phone plays music. At 20:11 the data is above the audio band, so it is video and counts.
            </p>
            <p>
              The Today page calls these minutes charged. focus measures data, not attention. If a page is open but loads
              nothing, the minutes after the short gap do not count.
            </p>
          </>
        }
        visual={<MinutesDiagram />}
        aside={<LiveGroups title="Your thresholds" describe={thresholds} />}
      />
      <Row
        title="Music and background audio"
        text={
          <>
            <p>
              Audio needs less data than video. A group can have an audio band: from the threshold up to a second, higher
              limit. Only minutes inside this band can be left out.
            </p>
            <p>
              Video above the band always counts, even just after you used YouTube Music. A very low video quality can fall
              inside the band. Then the lookups decide.
            </p>
            <p>
              The <PageLink to="/history">History</PageLink> page shows the minutes that were left out, under Exempt.
            </p>
          </>
        }
        visual={
          <InfoCard title="focus checks each device and minute in this order">
            <ol>
              <li>Data below the threshold: not counted.</li>
              <li>Data above the audio band, or the group has no audio band: counted.</li>
              <li>A music name, such as music.youtube.com, was looked up a short time ago: not counted.</li>
              <li>
                No shared name of the group was looked up a short time ago: not counted. A video on the screen keeps
                looking up names. Audio in the background does not.
              </li>
              <li>Otherwise: counted.</li>
            </ol>
            <p className="text-muted-foreground">
              A minute that is not counted here can still be filled as a short gap between two active minutes.
            </p>
          </InfoCard>
        }
      />
    </Section>
  );
}
