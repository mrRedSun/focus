import { useState } from "react";
import { Link, useSearchParams } from "react-router";
import { NoPeople } from "@/app/NoPeople";
import { PageHeader } from "@/app/PageHeader";
import { QueryState } from "@/app/QueryState";
import { FieldError } from "@/components/form/FieldError";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { useTimezone } from "@/features/me/queries";
import { useSelectedPerson } from "@/features/people/useSelectedPerson";
import { formatClock } from "@/lib/format";
import type { AnswerResult, Eligibility, NoRewardReason, Round } from "./api";
import { MasteryGrid } from "./components/MasteryGrid";
import { RoundPlay } from "./components/RoundPlay";
import { useGameStatus, useStartRound } from "./queries";

function noReward(reason: NoRewardReason, e: Eligibility): string {
  const g = e.group_name || "The group";
  switch (reason) {
    case "shadow":
      return `${g} is in shadow mode, so nothing is blocked to earn back.`;
    case "not_blocked":
      return `${g} is not blocked right now.`;
    case "unblocked":
      return `${g} is already unblocked for today.`;
    case "cap_reached":
      return `All ${String(e.max_rounds)} rewarded rounds for today are used.`;
    case "block_ends":
      return `The block of ${g} ends before a break would start.`;
    default:
      return "No group is blocked for this round.";
  }
}

/** Says before a round starts whether winning it earns minutes. */
function RewardNote({ e }: { e: Eligibility }) {
  if (e.rewardable) {
    const left = e.max_rounds > 0 ? ` (${String(e.rounds_today)} of ${String(e.max_rounds)} rewarded rounds used today)` : "";
    return (
      <Alert>
        <AlertTitle>
          Win this round to unblock {e.group_name} for {e.reward_min} minutes
        </AlertTitle>
        <AlertDescription>Answer all 10 questions correctly. Take your time; there is no timer.{left}</AlertDescription>
      </Alert>
    );
  }
  return (
    <Alert>
      <AlertTitle>Practice only: this round earns no minutes</AlertTitle>
      <AlertDescription>{noReward(e.reason, e)} You can still practise.</AlertDescription>
    </Alert>
  );
}

function WinCard({ res, timeZone, onAgain }: { res: AnswerResult; timeZone: string; onAgain: () => void }) {
  return (
    <div className="space-y-4 text-center" aria-live="polite">
      <p className="text-3xl font-semibold">Round won!</p>
      {res.grant ? (
        <p className="text-lg">
          The block is lifted until <span className="font-semibold tabular-nums">{formatClock(res.grant.until, timeZone)}</span>.
        </p>
      ) : (
        <p className="text-muted-foreground">
          {res.no_reward === "cap_reached"
            ? "Today's rewarded rounds are used, so this one earned no minutes."
            : res.round.rewarded
              ? "This round earned no minutes: the group is no longer blocked."
              : "Practice round: no minutes earned."}
        </p>
      )}
      <p className="text-sm text-muted-foreground">
        {res.round.answered} answers, {res.round.wrong} wrong.
      </p>
      <div className="flex flex-wrap justify-center gap-2">
        <Button onClick={onAgain}>Play again</Button>
        <Button variant="outline" asChild>
          <Link to="/">Back to Today</Link>
        </Button>
      </div>
    </div>
  );
}

export function PracticePage() {
  const { personId } = useSelectedPerson();
  const [params] = useSearchParams();
  const groupParam = Number(params.get("group"));
  const group = Number.isInteger(groupParam) && groupParam > 0 ? groupParam : null;
  const status = useGameStatus(personId, group);
  const start = useStartRound();
  const timeZone = useTimezone();
  const [round, setRound] = useState<Round | null>(null);
  const [won, setWon] = useState<AnswerResult | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const begin = async () => {
    if (personId === null) return;
    setWon(null);
    setNotice(null);
    try {
      setRound(await start.mutateAsync({ person: personId, group }));
    } catch {
      // shown below
    }
  };

  return (
    <>
      <PageHeader title="Multiplication" description="Ten questions from 3 × 3 to 12 × 12. Missed ones come back until they are right." />
      {personId === null ? (
        <NoPeople />
      ) : (
        <QueryState query={status}>
          {(s) => {
            const playing = round ?? (won === null ? s.active : null);
            return (
              <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_minmax(0,22rem)]">
                <Card>
                  <CardContent className="pt-6">
                    {won ? (
                      <WinCard res={won} timeZone={timeZone} onAgain={() => void begin()} />
                    ) : playing ? (
                      <RoundPlay
                        key={playing.id}
                        round={playing}
                        onWon={(res) => {
                          setRound(null);
                          setWon(res);
                        }}
                        onLost={(msg) => {
                          setRound(null);
                          setNotice(msg);
                          void status.refetch();
                        }}
                      />
                    ) : (
                      <div className="space-y-4">
                        {notice && <p className="text-sm text-muted-foreground">{notice}</p>}
                        <RewardNote e={s.eligibility} />
                        <Button size="lg" className="h-14 w-full text-lg sm:w-auto" onClick={() => void begin()} disabled={start.isPending}>
                          Start a round
                        </Button>
                        <FieldError message={start.error?.message} />
                      </div>
                    )}
                  </CardContent>
                </Card>
                <Card>
                  <CardHeader>
                    <CardTitle>Times tables</CardTitle>
                  </CardHeader>
                  <CardContent>
                    <MasteryGrid cells={s.mastery} showProducts={!playing} />
                    {playing && <p className="mt-2 text-center text-xs text-muted-foreground">Answers show again after the round.</p>}
                  </CardContent>
                </Card>
              </div>
            );
          }}
        </QueryState>
      )}
    </>
  );
}
