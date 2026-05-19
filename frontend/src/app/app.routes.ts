import { Routes } from "@angular/router"

export const routes: Routes = [
  {
    path: "mandelbrot",
    loadComponent: () => import("./features/mandelbrot/mandelbrot").then(c => c.Mandelbrot),
  },
  {
    path: "**",
    redirectTo: "mandelbrot",
  },
]
