import { Hero } from "@/components/landing/hero";
import { FundList } from "@/components/landing/fund-list";
import { CtaBanner, HowItWorks } from "@/components/landing/how-it-works";

export default function HomePage() {
  return (
    <>
      <Hero />
      <FundList />
      <HowItWorks />
      <CtaBanner />
    </>
  );
}
