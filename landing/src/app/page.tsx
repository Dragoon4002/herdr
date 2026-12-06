import Navbar from "@/components/Navbar";
import Hero from "@/components/Hero";
import Problem from "@/components/Problem";
import HowItWorks from "@/components/HowItWorks";
import Committee from "@/components/Committee";
import Hedera from "@/components/Hedera";
import Faq from "@/components/Faq";
import Footer from "@/components/Footer";
import SmoothScroll from "@/components/SmoothScroll";

export default function Home() {
  return (
    <SmoothScroll>
      <Navbar />
      <main>
        <Hero />
        <Problem />
        <HowItWorks />
        <Committee />
        <Hedera />
        <Faq />
      </main>
      <Footer />
    </SmoothScroll>
  );
}
