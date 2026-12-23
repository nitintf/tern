import { DeploySection } from "./deploy-section";
import { LandingFooter } from "./landing-footer";
import { LandingHero } from "./landing-hero";
import { LandingNav } from "./landing-nav";
import { OpenSourceSection } from "./open-source-section";
import { ProductSection } from "./product-section";
import { StartSection } from "./start-section";

/** The public page at /: what Tern is, and the two ways to run it. */
export function LandingPage() {
  return (
    <div className="mx-auto w-[calc(100%-48px)] max-w-[1560px] border-x">
      <LandingNav />
      <LandingHero />
      <DeploySection />
      <ProductSection />
      <OpenSourceSection />
      <StartSection />
      <LandingFooter />
    </div>
  );
}
