import { afterAll } from 'vite-plus/test'

// @wailsio/runtime polls every 50 ms from import until its first tick clears the poll; a file that ends sooner tears
// down jsdom first, and that tick then throws "window is not defined" into whichever file runs next.
afterAll(() => new Promise((resolve) => setTimeout(resolve, 60)))
