export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message);
    this.name = "ApiError";
  }

  get notFound() {
    return this.status === 404;
  }

  get unauthorized() {
    return this.status === 401 || this.status === 403;
  }
}
