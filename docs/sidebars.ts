import type {SidebarsConfig} from '@docusaurus/plugin-content-docs';

const cat = (label: string, items: string[]) => ({type: 'category' as const, label, collapsed: true, items});

const sidebars: SidebarsConfig = {
  docsSidebar: [
    'introduction',
    cat('Get started', ['guides/run-the-desk', 'guides/use-herdr-invest']),
    cat('Protocol', ['protocol/problem-and-pitch', 'protocol/status', 'protocol/architecture', 'protocol/trust-model', 'protocol/limitations', 'protocol/roadmap']),
    cat('Products', ['products/desk', 'products/herdr-invest', 'products/onboarding']),
    cat('Smart Contracts', ['contracts/overview', 'contracts/fund-vault', 'contracts/factory-and-faucet']),
    cat('Fund Mechanics', ['mechanics/pricing-and-nav', 'mechanics/fund-lifecycle']),
    cat('Hedera', ['hedera/network', 'hedera/hcs-topics', 'hedera/agent-identity']),
    cat('AI Desk', ['ai/committee', 'ai/risk-gate', 'ai/llm-connections', 'ai/memory']),
    cat('Desk Services', ['services/orchestrator', 'services/market-data', 'services/strategy-engine', 'services/forecast', 'services/executor', 'services/dashboard']),
    cat('Data and Integrations', ['data/data-and-coupling', 'data/integrations']),
    cat('Agent Access (Planned)', ['agent-access/overview']),
    cat('Development', ['development/running-locally', 'development/tech-stack']),
  ],
};

export default sidebars;
