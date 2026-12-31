/**
 * Posts a form and reports how much of it the server has received, which fetch
 * cannot do. A failure has the same shape as a `$fetch` failure.
 */
export function uploadForm<T>(
  url: string,
  form: FormData,
  onProgress: (percent: number) => void,
): Promise<T> {
  return new Promise((resolve, reject) => {
    const request = new XMLHttpRequest();
    request.open('POST', url);
    request.setRequestHeader('Accept', 'application/json');
    request.upload.addEventListener('progress', (event) => {
      if (event.lengthComputable)
        onProgress(Math.round((event.loaded / event.total) * 100));
    });
    request.addEventListener('load', () => {
      let data: unknown;
      try {
        data = JSON.parse(request.responseText);
      } catch {
        data = undefined;
      }
      if (request.status >= 200 && request.status < 300 && data) {
        resolve(data as T);
      } else {
        reject(
          Object.assign(new Error('Upload failed'), {
            statusCode: request.status,
            data,
          }),
        );
      }
    });
    request.addEventListener('error', () =>
      reject(new Error('The upload was interrupted. Check your connection.')),
    );
    request.send(form);
  });
}
