import {
  Briefcase,
  Coins,
  Globe2,
  GraduationCap,
  HeartHandshake,
  MoonStar,
  Sparkles,
  UtensilsCrossed,
} from "lucide-react";

export function ProgramIcon({
  ikon,
  className = "w-5 h-5",
}: {
  ikon: string;
  className?: string;
}) {
  switch (ikon) {
    case "moon":
      return <MoonStar className={className} />;
    case "coins":
      return <Coins className={className} />;
    case "briefcase":
      return <Briefcase className={className} />;
    case "utensils":
      return <UtensilsCrossed className={className} />;
    case "graduation":
      return <GraduationCap className={className} />;
    case "globe":
      return <Globe2 className={className} />;
    case "sparkles":
      return <Sparkles className={className} />;
    case "heart":
    default:
      return <HeartHandshake className={className} />;
  }
}
