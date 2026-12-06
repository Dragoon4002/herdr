import { setupServer } from "msw/node";
import { handlers, setMockSpeed } from "./handlers";

setMockSpeed(0);
export const server = setupServer(...handlers);
