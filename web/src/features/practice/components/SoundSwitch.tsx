import { Volume2, VolumeX } from "lucide-react";
import { useState } from "react";
import { useDirector } from "../effects/director-context";
import { storeSoundOn } from "../effects/sound";

export function SoundSwitch() {
  const { sound } = useDirector();
  const [on, setOn] = useState(sound.isOn());
  return (
    <button
      type="button"
      role="switch"
      aria-checked={on}
      aria-label="Sound"
      title={on ? "Sound is on" : "Sound is off"}
      className="ar-tool"
      onMouseDown={(e) => { e.preventDefault(); }}
      onClick={() => {
        setOn(!on);
        storeSoundOn(!on);
        sound.setOn(!on);
      }}
    >
      {on ? <Volume2 aria-hidden /> : <VolumeX aria-hidden />}
    </button>
  );
}
